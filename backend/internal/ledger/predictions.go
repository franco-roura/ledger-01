package ledger

import (
	"bytes"
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/franco-roura/ledger-01/backend/internal/db/dbq"
	"github.com/franco-roura/ledger-01/backend/internal/importer"
	"github.com/google/uuid"
)

// Predicted instalments. When a card statement shows instalment N of M of a purchase, importing
// it also creates instalments N+1..M as predicted expenses on the card, a month apart from the
// statement date. They are upcoming debt only: never spending or part of a balance, whatever
// their date. The next statement's review lists the ones that are due and asks which of its lines
// each one was (suggesting the line with the same purchase and instalment number); a matched line
// replaces its prediction. A prediction no line matches stays as upcoming debt, unless the review
// removes it with the purchase's later ones (paid off early or refunded).

// predictionWindow is how long after a statement's date a prediction still counts as due on it:
// statements are issued about a month apart, not on the same day.
const predictionWindow = 10 * 24 * time.Hour

// ImportPrediction is a predicted instalment due on the statement being imported.
type ImportPrediction struct {
	ID         uuid.UUID
	WalletID   uuid.UUID
	Date       time.Time
	Amount     int64 // positive
	Note       string
	CategoryID *uuid.UUID
	// How many predictions of the same purchase come after this one.
	Later int
	// The row of the file it most likely is (same purchase and instalment), or -1.
	Suggested int
}

// PredictionChoice says what the review decided for a due prediction.
type PredictionChoice struct {
	ID uuid.UUID
	// The row of the file it was (that row replaces it), or -1 for none.
	Row int
	// With Row -1: remove it and the purchase's later predictions (paid off early or refunded).
	// Otherwise it stays as upcoming debt.
	Remove bool
}

type prediction struct {
	dbq.WalletPredictionsRow
	key string
	no  int
}

func (s *Service) walletPredictions(ctx context.Context, q *dbq.Queries, a Actor, walletIDs []uuid.UUID) ([]prediction, error) {
	rows, err := q.WalletPredictions(ctx, dbq.WalletPredictionsParams{HouseholdID: a.HouseholdID, WalletIds: walletIDs})
	if err != nil {
		return nil, err
	}
	out := make([]prediction, 0, len(rows))
	for _, r := range rows {
		if r.PredictionKey == nil || r.PredictionNo == nil {
			continue
		}
		out = append(out, prediction{WalletPredictionsRow: r, key: *r.PredictionKey, no: int(*r.PredictionNo)})
	}
	return out, nil
}

// cardWalletIDs are the wallets a card statement imports into.
func (rd importRead) cardWalletIDs() []uuid.UUID {
	var ids []uuid.UUID
	for _, w := range rd.cards {
		if w != nil && !slices.Contains(ids, w.ID) {
			ids = append(ids, w.ID)
		}
	}
	slices.SortFunc(ids, func(x, y uuid.UUID) int { return bytes.Compare(x[:], y[:]) })
	return ids
}

// statementDate is the latest date among a statement's rows: instalments are dated on the
// statement's issue date.
func statementDate(rows []ImportRow) time.Time {
	var d time.Time
	for _, r := range rows {
		if r.Err == "" && r.Date.After(d) {
			d = r.Date
		}
	}
	return d
}

// duePredictions lists the card's predictions due on this statement, soonest first, with the row
// each one most likely is.
func (s *Service) duePredictions(ctx context.Context, q *dbq.Queries, a Actor, rd importRead) ([]ImportPrediction, error) {
	ids := rd.cardWalletIDs()
	on := statementDate(rd.rows)
	if len(ids) == 0 || on.IsZero() {
		return nil, nil
	}
	preds, err := s.walletPredictions(ctx, q, a, ids)
	if err != nil {
		return nil, err
	}
	cutoff := on.Add(predictionWindow)
	taken := map[int]bool{}
	var out []ImportPrediction
	for _, p := range preds {
		if p.OccurredOn.After(cutoff) {
			continue
		}
		ip := ImportPrediction{
			ID: p.ID, WalletID: p.WalletID, Date: p.OccurredOn, Amount: p.AmountMinor, Note: p.Note,
			CategoryID: p.CategoryID, Suggested: -1,
		}
		for _, o := range preds {
			if o.WalletID == p.WalletID && o.key == p.key && o.no > p.no {
				ip.Later++
			}
		}
		for i, r := range rd.rows {
			if taken[i] || r.Err != "" || r.DupReason != "" || r.Kind != KindExpense || r.WalletID != p.WalletID {
				continue
			}
			if in, ok := importer.ParseInstalment(r.Note); ok && in.Key() == p.key && in.N == p.no {
				ip.Suggested = i
				taken[i] = true
				break
			}
		}
		out = append(out, ip)
	}
	slices.SortStableFunc(out, func(x, y ImportPrediction) int { return x.Date.Compare(y.Date) })
	return out, nil
}

// applyPredictions carries out the review's choices for due predictions (rowTx maps a chosen
// row of the file to the transaction it imported as), then predicts the instalments still to
// come of every instalment row imported. Runs inside the commit's transaction.
func (s *Service) applyPredictions(ctx context.Context, q *dbq.Queries, a Actor, rd importRead, due []ImportPrediction,
	choices []PredictionChoice, rowTx map[int]uuid.UUID, rowCategory map[int]uuid.UUID,
) error {
	dueByID := map[uuid.UUID]ImportPrediction{}
	for _, p := range due {
		dueByID[p.ID] = p
	}
	preds, err := s.walletPredictions(ctx, q, a, rd.cardWalletIDs())
	if err != nil {
		return err
	}
	byID := map[uuid.UUID]prediction{}
	for _, p := range preds {
		byID[p.ID] = p
	}

	var remove []uuid.UUID
	seen := map[uuid.UUID]bool{}
	rowUsed := map[int]bool{}
	for i, c := range choices {
		field := fmt.Sprintf("predictions[%d]", i)
		due, ok := dueByID[c.ID]
		if !ok || seen[c.ID] {
			return invalid(field+".id", "isn't a prediction due on this statement, or is chosen twice")
		}
		seen[c.ID] = true
		switch {
		case c.Row >= 0:
			if _, imported := rowTx[c.Row]; !imported || rowUsed[c.Row] {
				return invalid(field+".row", "row %d isn't imported, or already replaces another prediction", c.Row+1)
			}
			if r := rd.rows[c.Row]; r.WalletID != due.WalletID || r.Kind != KindExpense {
				return invalid(field+".row", "row %d isn't an expense of the same card", c.Row+1)
			}
			rowUsed[c.Row] = true
			remove = append(remove, c.ID)
		case c.Remove:
			p := byID[c.ID]
			for _, o := range preds {
				if o.WalletID == p.WalletID && o.key == p.key && o.no >= p.no {
					remove = append(remove, o.ID)
				}
			}
		}
	}
	if len(remove) > 0 {
		if _, err := q.DeletePredictions(ctx, dbq.DeletePredictionsParams{HouseholdID: a.HouseholdID, Ids: uniqueIDs(remove)}); err != nil {
			return err
		}
	}
	removed := map[uuid.UUID]bool{}
	for _, id := range remove {
		removed[id] = true
	}

	// What remains predicted, by wallet and purchase, so a later statement doesn't predict the same
	// instalment twice. A purchase removed just now (paid off or refunded) isn't predicted again.
	type slot struct {
		wallet uuid.UUID
		key    string
		no     int
	}
	exists := map[slot]bool{}
	gone := map[[2]string]bool{}
	for _, p := range preds {
		if removed[p.ID] {
			if !rowReplaced(choices, p.ID) {
				gone[[2]string{p.WalletID.String(), p.key}] = true
			}
			continue
		}
		exists[slot{p.WalletID, p.key, p.no}] = true
	}

	rows := make([]int, 0, len(rowTx))
	for i := range rowTx {
		rows = append(rows, i)
	}
	slices.Sort(rows)
	for _, i := range rows {
		r := rd.rows[i]
		cat, ok := rowCategory[i]
		if r.Kind != KindExpense || !ok {
			continue
		}
		in, ok := importer.ParseInstalment(r.Note)
		if !ok || in.N >= in.M || gone[[2]string{r.WalletID.String(), in.Key()}] {
			continue
		}
		for n := in.N + 1; n <= in.M; n++ {
			if exists[slot{r.WalletID, in.Key(), n}] {
				continue
			}
			key, no := in.Key(), int16(n)
			if err := q.InsertPrediction(ctx, dbq.InsertPredictionParams{
				ID: newID(), HouseholdID: a.HouseholdID, WalletID: r.WalletID, CategoryID: &cat,
				AmountMinor: abs(r.Amount), OccurredOn: addMonthsClamped(r.Date, n-in.N), Note: in.Note(n),
				CreatedBy: &a.UserID, PredictionKey: &key, PredictionNo: &no,
			}); err != nil {
				return dbErr(err, "predicted instalment")
			}
			exists[slot{r.WalletID, in.Key(), n}] = true
		}
	}
	return nil
}

// rowReplaced says whether the review matched this prediction to a row of the file.
func rowReplaced(choices []PredictionChoice, id uuid.UUID) bool {
	for _, c := range choices {
		if c.ID == id {
			return c.Row >= 0
		}
	}
	return false
}
