package ledger_test

import (
	"context"
	"testing"

	"github.com/franco-roura/ledger-01/backend/internal/importer"
	"github.com/franco-roura/ledger-01/backend/internal/importer/pdftest"
	"github.com/franco-roura/ledger-01/backend/internal/ledger"
	"github.com/google/uuid"
)

// A made-up statement in pesos with no payment line, so every line imports as an expense.
func instalmentStatement(issued string, rows ...pdftest.ItauVisaRow) []byte {
	return pdftest.ItauVisa(issued, "16/11/26", "14/12/26", rows, "1.000,00", "0,00", false)
}

// review stages a statement for the card and reads it with the card's wallets linked.
func (f cardFixture) review(content []byte) (uuid.UUID, importer.Mapping, []ledger.ImportRow, []ledger.ImportPrediction) {
	f.t.Helper()
	up, m, _ := f.upload(f.cardUYU.ID, content, f.link)
	rows, _, preds, err := f.svc.ReviewImport(context.Background(), f.a, up.BatchID, m, 0)
	if err != nil {
		f.t.Fatal(err)
	}
	return up.BatchID, m, rows, preds
}

func (f cardFixture) expensesOf(rows []ledger.ImportRow) []ledger.ImportChoice {
	var out []ledger.ImportChoice
	for _, r := range rows {
		if r.Err == "" && !r.Duplicate() && r.Kind == ledger.KindExpense {
			out = append(out, ledger.ImportChoice{Index: r.Index, CategoryID: f.expense})
		}
	}
	return out
}

func (f cardFixture) upcoming() []ledger.Transaction {
	f.t.Helper()
	ts, err := f.svc.ListUpcoming(context.Background(), f.a, &f.cardUYU.ID, nil, on("2027-03-01"))
	if err != nil {
		f.t.Fatal(err)
	}
	// Predicted rows are upcoming whatever their date; nothing real is dated this late.
	for _, tx := range ts {
		if !tx.Predicted {
			f.t.Fatalf("a real row is upcoming: %+v", tx)
		}
	}
	return ts
}

func TestStatementPredictsRemainingInstalments(t *testing.T) {
	f := newCardFixture(t)
	ctx := context.Background()
	card := ledger.WalletCreditCard
	if _, err := f.svc.UpdateWallet(ctx, f.a, f.cardUYU.ID, ledger.WalletPatch{Type: &card}); err != nil {
		t.Fatal(err)
	}

	// November: the second of four instalments of a sofa, plus a one-off purchase.
	batch, m, rows, preds := f.review(instalmentStatement("03/11/26",
		pdftest.ItauVisaRow{Date: "13 09 26", Card: "1234", Detail: "MUEBLERIA SUR", Instalment: "2/ 4", Pesos: "1500,00"},
		pdftest.ItauVisaRow{Date: "28 10 26", Card: "1234", Detail: "LIBRERIA NORTE", Pesos: "300,00"},
	))
	if len(preds) != 0 {
		t.Fatalf("first statement has due predictions: %+v", preds)
	}
	if _, err := f.svc.CommitImportReview(ctx, f.a, batch, m, f.expensesOf(rows), nil, false); err != nil {
		t.Fatal(err)
	}
	up := f.upcoming()
	if len(up) != 2 || !up[0].Predicted || up[0].Note != "MUEBLERIA SUR 3/4 (13/09/26)" ||
		up[0].OccurredOn.Format("2006-01-02") != "2026-12-03" || up[1].Note != "MUEBLERIA SUR 4/4 (13/09/26)" ||
		up[0].Amount != 1500_00 || up[0].CategoryID == nil || *up[0].CategoryID != f.expense {
		t.Fatalf("predicted = %+v", up)
	}

	// Predictions never count as spending or in the balance, even once their date has passed;
	// they count as the card's upcoming debt.
	later := on("2027-03-01")
	w, err := f.svc.GetWalletOn(ctx, f.a, f.cardUYU.ID, later)
	if err != nil {
		t.Fatal(err)
	}
	if w.Balance != -1800_00 {
		t.Fatalf("card balance = %d, want -180000", w.Balance)
	}
	d, err := f.svc.Dashboard(ctx, f.a, ledger.ReportFilter{From: on("2026-10-01"), To: on("2027-02-28"),
		Today: later, Currency: "UYU", WalletIDs: []uuid.UUID{f.cardUYU.ID}}, ledger.BucketMonth)
	if err != nil {
		t.Fatal(err)
	}
	if d.Expenses != 1800_00 {
		t.Fatalf("expenses = %d, want 180000", d.Expenses)
	}
	nw, err := f.svc.NetWorthFor(ctx, f.a, ledger.ReportFilter{From: on("2026-11-01"), To: on("2027-02-28"), Today: later, Currency: "UYU"}, ledger.BucketMonth)
	if err != nil {
		t.Fatal(err)
	}
	if nw.UpcomingDebt != 3000_00 {
		t.Fatalf("upcoming debt = %d, want 300000", nw.UpcomingDebt)
	}

	// December: instalment 3 arrives and replaces its prediction; a new purchase in 2 instalments.
	batch, m, rows, preds = f.review(instalmentStatement("03/12/26",
		pdftest.ItauVisaRow{Date: "13 09 26", Card: "1234", Detail: "MUEBLERIA SUR", Instalment: "3/ 4", Pesos: "1500,00"},
		pdftest.ItauVisaRow{Date: "20 11 26", Card: "1234", Detail: "TIENDA AZUL", Instalment: "1/ 2", Pesos: "800,00"},
	))
	if len(preds) != 1 || preds[0].Note != "MUEBLERIA SUR 3/4 (13/09/26)" || preds[0].Later != 1 || preds[0].Suggested < 0 ||
		rows[preds[0].Suggested].Note != "MUEBLERIA SUR 3/4 (13/09/26)" {
		t.Fatalf("due predictions = %+v", preds)
	}
	if _, err := f.svc.CommitImportReview(ctx, f.a, batch, m, f.expensesOf(rows),
		[]ledger.PredictionChoice{{ID: preds[0].ID, Row: preds[0].Suggested}}, false); err != nil {
		t.Fatal(err)
	}
	up = f.upcoming()
	notes := map[string]bool{}
	for _, u := range up {
		notes[u.Note] = u.Predicted
	}
	if len(up) != 2 || !notes["MUEBLERIA SUR 4/4 (13/09/26)"] || !notes["TIENDA AZUL 2/2 (20/11/26)"] {
		t.Fatalf("after december, predicted = %+v", up)
	}
	if w, _ := f.svc.GetWalletOn(ctx, f.a, f.cardUYU.ID, later); w.Balance != -4100_00 {
		t.Fatalf("card balance after december = %d, want -410000", w.Balance)
	}

	// January: the sofa's last instalment isn't there (paid off early), and the shop's purchase was
	// refunded. Removing the sofa's prediction settles it; the shop's stays when kept.
	batch, m, rows, preds = f.review(instalmentStatement("03/01/27",
		pdftest.ItauVisaRow{Date: "28 12 26", Card: "1234", Detail: "LIBRERIA NORTE", Pesos: "100,00"},
	))
	if len(preds) != 2 || preds[0].Suggested != -1 || preds[1].Suggested != -1 {
		t.Fatalf("january due = %+v", preds)
	}
	var choices []ledger.PredictionChoice
	for _, p := range preds {
		choices = append(choices, ledger.PredictionChoice{ID: p.ID, Row: -1, Remove: p.Note == "MUEBLERIA SUR 4/4 (13/09/26)"})
	}
	if _, err := f.svc.CommitImportReview(ctx, f.a, batch, m, f.expensesOf(rows), choices, false); err != nil {
		t.Fatal(err)
	}
	up = f.upcoming()
	if len(up) != 1 || up[0].Note != "TIENDA AZUL 2/2 (20/11/26)" || !up[0].Predicted {
		t.Fatalf("after january, predicted = %+v", up)
	}

}
