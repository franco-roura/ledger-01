package rpc

import (
	"context"
	"fmt"

	"connectrpc.com/connect"
	v1 "github.com/franco-roura/ledger-01/backend/gen/ledger/v1"
	"github.com/franco-roura/ledger-01/backend/internal/importer"
	"github.com/franco-roura/ledger-01/backend/internal/importer/banks"
	"github.com/franco-roura/ledger-01/backend/internal/ledger"
	"github.com/franco-roura/ledger-01/backend/internal/money"
	"github.com/google/uuid"
)

// ImportReadMaxBytes caps an ImportService request: a 4 MB file is ~5.6 MB as base64 in JSON.
const ImportReadMaxBytes = 6 << 20

func optColumn(c *int32) int {
	if c == nil {
		return -1
	}
	return int(*c)
}

func protoColumn(c int) *int32 {
	if c < 0 {
		return nil
	}
	v := int32(c)
	return &v
}

func mappingFromProto(m *v1.ImportMapping) (importer.Mapping, error) {
	if m == nil {
		return importer.Mapping{}, &ledger.InvalidError{Field: "mapping", Msg: "is required"}
	}
	out := importer.Mapping{
		Skip: int(m.SkipRows), HasHeader: m.HasHeader, Date: int(m.DateColumn), DateFormat: m.DateFormat, Amount: optColumn(m.AmountColumn),
		Debit: optColumn(m.DebitColumn), Credit: optColumn(m.CreditColumn), Note: optColumn(m.NoteColumn),
		Category: optColumn(m.CategoryColumn), Bank: m.Bank, PaidFrom: m.PaidFromWalletId,
		CardWallets: m.CardWalletIds, PayingWallets: m.PayingWalletIds,
	}
	switch m.Sign {
	case v1.ImportSign_IMPORT_SIGN_NEGATIVE_IS_EXPENSE:
		out.Sign = importer.NegativeIsExpense
	case v1.ImportSign_IMPORT_SIGN_POSITIVE_IS_EXPENSE:
		out.Sign = importer.PositiveIsExpense
	}
	switch m.DecimalSeparator {
	case v1.DecimalSeparator_DECIMAL_SEPARATOR_DOT:
		out.Decimal = '.'
	case v1.DecimalSeparator_DECIMAL_SEPARATOR_COMMA:
		out.Decimal = ','
	}
	return out, nil
}

func mappingToProto(m importer.Mapping) *v1.ImportMapping {
	out := &v1.ImportMapping{
		SkipRows: int32(m.Skip), HasHeader: m.HasHeader, DateColumn: int32(max(m.Date, 0)), DateFormat: m.DateFormat, AmountColumn: protoColumn(m.Amount),
		DebitColumn: protoColumn(m.Debit), CreditColumn: protoColumn(m.Credit), NoteColumn: protoColumn(m.Note),
		CategoryColumn: protoColumn(m.Category), Bank: m.Bank, CardWalletIds: m.CardWallets, PayingWalletIds: m.PayingWallets,
	}
	switch m.Sign {
	case importer.NegativeIsExpense:
		out.Sign = v1.ImportSign_IMPORT_SIGN_NEGATIVE_IS_EXPENSE
	case importer.PositiveIsExpense:
		out.Sign = v1.ImportSign_IMPORT_SIGN_POSITIVE_IS_EXPENSE
	}
	switch m.Decimal {
	case '.':
		out.DecimalSeparator = v1.DecimalSeparator_DECIMAL_SEPARATOR_DOT
	case ',':
		out.DecimalSeparator = v1.DecimalSeparator_DECIMAL_SEPARATOR_COMMA
	}
	return out
}

func importRowToProto(r ledger.ImportRow) *v1.ImportRow {
	out := &v1.ImportRow{Index: int32(r.Index), Cells: r.Cells, Error: r.Err, Currency: r.Currency}
	if r.WalletID != uuid.Nil {
		out.WalletId = r.WalletID.String()
	}
	if r.Err != "" {
		return out
	}
	out.OccurredOn = money.FormatDate(r.Date)
	out.AmountMinor = r.Amount
	if out.AmountMinor < 0 {
		out.AmountMinor = -out.AmountMinor
	}
	out.Kind = kindToProto(r.Kind)
	out.Note = r.Note
	if r.CategoryID != nil {
		out.CategoryId = r.CategoryID.String()
	}
	out.CategorySource = r.CategorySource
	out.Rename = r.Rename
	out.Duplicate = r.Duplicate()
	out.DuplicateReason = map[string]v1.ImportDuplicate{
		ledger.DupImported: v1.ImportDuplicate_IMPORT_DUPLICATE_IMPORTED,
		ledger.DupSame:     v1.ImportDuplicate_IMPORT_DUPLICATE_SAME,
		ledger.DupSimilar:  v1.ImportDuplicate_IMPORT_DUPLICATE_SIMILAR,
		ledger.DupFile:     v1.ImportDuplicate_IMPORT_DUPLICATE_FILE,
	}[r.DupReason]
	if !r.MatchDate.IsZero() {
		out.MatchNote, out.MatchDate = r.MatchNote, money.FormatDate(r.MatchDate)
	}
	out.DiscountMinor, out.DiscountNotes = r.Discount, r.DiscountNotes
	if r.MergedInto >= 0 {
		v := int32(r.MergedInto)
		out.MergedInto = &v
	}
	if r.DiscountTarget != nil {
		out.DiscountsTransactionId = r.DiscountTarget.String()
		out.DiscountsNote, out.DiscountsDate = r.TargetNote, money.FormatDate(r.TargetDate)
	}
	if r.RefundedBy >= 0 {
		v := int32(r.RefundedBy)
		out.RefundedBy = &v
	}
	if r.RefundOf >= 0 {
		v := int32(r.RefundOf)
		out.RefundOf = &v
	}
	if r.RefundsNote != "" {
		out.RefundsNote, out.RefundsDate = r.RefundsNote, money.FormatDate(r.RefundsDate)
	}
	for _, p := range r.Payments {
		out.Payments = append(out.Payments, &v1.ImportCardDebit{
			TransactionId: p.ID.String(), WalletId: p.WalletID.String(), WalletName: p.WalletName, Currency: p.Currency,
			AmountMinor: p.Amount, OccurredOn: money.FormatDate(p.Date), Note: p.Note, PartMinor: p.Part,
			RateUnchecked: p.RateUnchecked,
		})
	}
	return out
}

func (s *Server) UploadImportFile(ctx context.Context, req *connect.Request[v1.UploadImportFileRequest]) (*connect.Response[v1.UploadImportFileResponse], error) {
	a, err := s.actor(ctx)
	if err != nil {
		return nil, err
	}
	wallet, err := parseID("wallet_id", req.Msg.WalletId)
	if err != nil {
		return nil, s.fail(ctx, err)
	}
	u, err := s.svc.UploadImport(ctx, a, wallet, req.Msg.FileName, req.Msg.Content)
	if err != nil {
		return nil, s.fail(ctx, err)
	}
	sample := make([]*v1.ImportCells, len(u.Sample))
	for i, row := range u.Sample {
		sample[i] = &v1.ImportCells{Cells: row}
	}
	out := &v1.UploadImportFileResponse{
		BatchId: u.BatchID.String(), ColumnCount: int32(u.Columns), RowCount: int32(u.Rows), Sample: sample,
		Mapping: mappingToProto(u.Mapping), SavedMapping: u.SavedMapping, Format: u.Info.Format,
		Encoding: u.Info.Encoding, Delimiter: u.Info.Delimiter, DateFormats: importer.DateFormats,
		Banks: banksToProto(),
	}
	if st := u.Statement; st != nil {
		out.Statement = &v1.ImportStatement{BankName: st.Bank, IssuedOn: money.FormatDate(st.Issued), DueOn: money.FormatDate(st.Due)}
		for _, c := range st.Currencies {
			out.Statement.Currencies = append(out.Statement.Currencies, &v1.ImportStatementCurrency{
				Currency: c.Code, Lines: int32(c.Lines), SpentMinor: c.Spent,
			})
		}
	}
	return connect.NewResponse(out), nil
}

func (s *Server) PreviewImport(ctx context.Context, req *connect.Request[v1.PreviewImportRequest]) (*connect.Response[v1.PreviewImportResponse], error) {
	a, err := s.actor(ctx)
	if err != nil {
		return nil, err
	}
	batch, err := parseID("batch_id", req.Msg.BatchId)
	if err != nil {
		return nil, s.fail(ctx, err)
	}
	m, err := mappingFromProto(req.Msg.Mapping)
	if err != nil {
		return nil, s.fail(ctx, err)
	}
	rows, total, preds, err := s.svc.ReviewImport(ctx, a, batch, m, int(req.Msg.Limit))
	if err != nil {
		return nil, s.fail(ctx, err)
	}
	out := make([]*v1.ImportRow, len(rows))
	for i, r := range rows {
		out[i] = importRowToProto(r)
	}
	ps := make([]*v1.ImportPrediction, len(preds))
	for i, p := range preds {
		ps[i] = &v1.ImportPrediction{
			Id: p.ID.String(), WalletId: p.WalletID.String(), OccurredOn: money.FormatDate(p.Date), AmountMinor: p.Amount,
			Note: p.Note, LaterCount: int32(p.Later), SuggestedRow: int32(p.Suggested),
		}
		if p.CategoryID != nil {
			ps[i].CategoryId = p.CategoryID.String()
		}
	}
	return connect.NewResponse(&v1.PreviewImportResponse{Rows: out, Total: int32(total), Predictions: ps}), nil
}

func (s *Server) CommitImport(ctx context.Context, req *connect.Request[v1.CommitImportRequest]) (*connect.Response[v1.CommitImportResponse], error) {
	a, err := s.actor(ctx)
	if err != nil {
		return nil, err
	}
	m := req.Msg
	batch, err := parseID("batch_id", m.BatchId)
	if err != nil {
		return nil, s.fail(ctx, err)
	}
	mapping, err := mappingFromProto(m.Mapping)
	if err != nil {
		return nil, s.fail(ctx, err)
	}
	choices := make([]ledger.ImportChoice, len(m.Rows))
	for i, r := range m.Rows {
		choices[i].Index = int(r.Index)
		choices[i].Note = r.Note
		// Empty only for discounts of earlier purchases and card payments; the service checks the rest.
		if r.CategoryId == "" {
			continue
		}
		if choices[i].CategoryID, err = parseID("rows.category_id", r.CategoryId); err != nil {
			return nil, s.fail(ctx, err)
		}
	}
	preds := make([]ledger.PredictionChoice, len(m.Predictions))
	for i, p := range m.Predictions {
		if preds[i].ID, err = parseID(fmt.Sprintf("predictions[%d].id", i), p.Id); err != nil {
			return nil, s.fail(ctx, err)
		}
		preds[i].Row, preds[i].Remove = int(p.Row), p.Remove
	}
	n, err := s.svc.CommitImportReview(ctx, a, batch, mapping, choices, preds, m.SaveMapping)
	if err != nil {
		return nil, s.fail(ctx, err)
	}
	return connect.NewResponse(&v1.CommitImportResponse{ImportedCount: n}), nil
}

func ruleToProto(r ledger.CategoryRule) *v1.CategoryRule {
	return &v1.CategoryRule{Id: r.ID.String(), Pattern: r.Pattern, CategoryId: r.CategoryID.String(), Rename: r.Rename}
}

func (s *Server) ListCategoryRules(ctx context.Context, _ *connect.Request[v1.ListCategoryRulesRequest]) (*connect.Response[v1.ListCategoryRulesResponse], error) {
	a, err := s.actor(ctx)
	if err != nil {
		return nil, err
	}
	rules, err := s.svc.ListCategoryRules(ctx, a)
	if err != nil {
		return nil, s.fail(ctx, err)
	}
	out := make([]*v1.CategoryRule, len(rules))
	for i, r := range rules {
		out[i] = ruleToProto(r)
	}
	return connect.NewResponse(&v1.ListCategoryRulesResponse{Rules: out}), nil
}

func (s *Server) CreateCategoryRule(ctx context.Context, req *connect.Request[v1.CreateCategoryRuleRequest]) (*connect.Response[v1.CreateCategoryRuleResponse], error) {
	a, err := s.actor(ctx)
	if err != nil {
		return nil, err
	}
	cat, err := parseID("category_id", req.Msg.CategoryId)
	if err != nil {
		return nil, s.fail(ctx, err)
	}
	r, n, prev, err := s.svc.CreateCategoryRule(ctx, a, ledger.CategoryRule{Pattern: req.Msg.Pattern, CategoryID: cat, Rename: req.Msg.Rename})
	if err != nil {
		return nil, s.fail(ctx, err)
	}
	return connect.NewResponse(&v1.CreateCategoryRuleResponse{Rule: ruleToProto(r), Renamable: int32(n), PreviousRename: prev}), nil
}

func (s *Server) UpdateCategoryRule(ctx context.Context, req *connect.Request[v1.UpdateCategoryRuleRequest]) (*connect.Response[v1.UpdateCategoryRuleResponse], error) {
	a, err := s.actor(ctx)
	if err != nil {
		return nil, err
	}
	id, err := parseID("id", req.Msg.Id)
	if err != nil {
		return nil, s.fail(ctx, err)
	}
	cat, err := parseID("category_id", req.Msg.CategoryId)
	if err != nil {
		return nil, s.fail(ctx, err)
	}
	r, n, err := s.svc.UpdateCategoryRule(ctx, a, ledger.CategoryRule{ID: id, Pattern: req.Msg.Pattern, CategoryID: cat, Rename: req.Msg.Rename})
	if err != nil {
		return nil, s.fail(ctx, err)
	}
	return connect.NewResponse(&v1.UpdateCategoryRuleResponse{Rule: ruleToProto(r), Renamable: int32(n)}), nil
}

func (s *Server) RenameRuleTransactions(ctx context.Context, req *connect.Request[v1.RenameRuleTransactionsRequest]) (*connect.Response[v1.RenameRuleTransactionsResponse], error) {
	a, err := s.actor(ctx)
	if err != nil {
		return nil, err
	}
	id, err := parseID("rule_id", req.Msg.RuleId)
	if err != nil {
		return nil, s.fail(ctx, err)
	}
	n, err := s.svc.RenameRuleTransactions(ctx, a, id, req.Msg.PreviousRename)
	if err != nil {
		return nil, s.fail(ctx, err)
	}
	return connect.NewResponse(&v1.RenameRuleTransactionsResponse{RenamedCount: n}), nil
}

func (s *Server) DeleteCategoryRule(ctx context.Context, req *connect.Request[v1.DeleteCategoryRuleRequest]) (*connect.Response[v1.DeleteCategoryRuleResponse], error) {
	a, err := s.actor(ctx)
	if err != nil {
		return nil, err
	}
	id, err := parseID("id", req.Msg.Id)
	if err != nil {
		return nil, s.fail(ctx, err)
	}
	if err := s.svc.DeleteCategoryRule(ctx, a, id); err != nil {
		return nil, s.fail(ctx, err)
	}
	return connect.NewResponse(&v1.DeleteCategoryRuleResponse{}), nil
}

func banksToProto() []*v1.ImportBank {
	var out []*v1.ImportBank
	for _, b := range banks.All() {
		// Statement readers are picked by the PDF, not from a table's columns.
		if b.Statement == nil {
			out = append(out, &v1.ImportBank{Id: b.ID, Name: b.Name, Country: b.Country})
		}
	}
	return out
}
