package grpc

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	ledgerv1 "example.com/finance/api/gen/ledger/v1"
	"example.com/finance/ledger/internal/domain"
)

type fakeLedger struct {
	err     error
	added   []domain.Transaction
	budgets []domain.Budget
	filter  domain.TransactionFilter

	importUserID int64
	importData   []byte
}

func (f *fakeLedger) AddTransaction(_ context.Context, tx *domain.Transaction) error {
	if f.err != nil {
		return f.err
	}
	tx.ID = 7
	tx.CreatedAt = time.Date(2025, 9, 10, 12, 0, 0, 0, time.UTC)
	f.added = append(f.added, *tx)
	return nil
}

func (f *fakeLedger) ListTransactions(_ context.Context, _ int64, filter domain.TransactionFilter) ([]domain.Transaction, error) {
	f.filter = filter
	return f.added, f.err
}

func (f *fakeLedger) SetBudget(_ context.Context, b domain.Budget) (domain.Budget, error) {
	if f.err != nil {
		return domain.Budget{}, f.err
	}
	b.Category = domain.NormalizeCategory(b.Category)
	f.budgets = append(f.budgets, b)
	return b, nil
}

func (f *fakeLedger) ListBudgets(context.Context, int64) ([]domain.Budget, error) {
	return f.budgets, f.err
}

func (f *fakeLedger) GetReportSummary(_ context.Context, _ int64, from, to string) (domain.Report, error) {
	return domain.Report{From: from, To: to, Months: 1, Total: 75050, Categories: []domain.CategorySummary{
		{Category: "food", Spent: 45050, Limit: 100000, Percent: 45.05},
		{Category: "taxi", Spent: 30000},
	}}, f.err
}

func (f *fakeLedger) ExportTransactions(context.Context, int64, string, string) ([]byte, error) {
	if f.err != nil {
		return nil, f.err
	}
	return []byte("date,amount,category,description\n"), nil
}

func (f *fakeLedger) ImportTransactions(_ context.Context, userID int64, data []byte) (domain.ImportResult, error) {
	if f.err != nil {
		return domain.ImportResult{}, f.err
	}
	f.importUserID = userID
	f.importData = data
	return domain.ImportResult{Total: 3, Imported: 2, Errors: []domain.ImportError{{Line: 3, Message: "invalid date"}}}, nil
}

func TestCreateTransaction(t *testing.T) {
	fake := &fakeLedger{}
	h := NewHandler(fake)

	resp, err := h.CreateTransaction(context.Background(), &ledgerv1.CreateTransactionRequest{
		UserId: 1, Amount: 45000, Category: "food", Description: "lunch", Date: "2025-09-10",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(fake.added) != 1 || fake.added[0].UserID != 1 {
		t.Fatalf("expected transaction of user 1 to be passed to usecase, got %+v", fake.added)
	}
	got := resp.GetTransaction()
	if got.GetId() != 7 || got.GetAmount() != 45000 || got.GetCategory() != "food" ||
		got.GetDescription() != "lunch" || got.GetDate() != "2025-09-10" {
		t.Errorf("unexpected transaction: %v", got)
	}
	if !got.GetCreatedAt().AsTime().Equal(fake.added[0].CreatedAt) {
		t.Errorf("unexpected created_at: %v", got.GetCreatedAt().AsTime())
	}
}

func TestHandlerErrors(t *testing.T) {
	tests := []struct {
		name     string
		err      error
		wantCode codes.Code
	}{
		{"validation", domain.ErrUserRequired, codes.InvalidArgument},
		{"budget exceeded", fmt.Errorf("%w for category %q", domain.ErrBudgetExceeded, "food"), codes.FailedPrecondition},
		{"internal", errors.New("connection refused"), codes.Internal},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := NewHandler(&fakeLedger{err: tt.err})
			ctx := context.Background()

			_, err := h.CreateTransaction(ctx, &ledgerv1.CreateTransactionRequest{UserId: 1})
			if code := status.Code(err); code != tt.wantCode {
				t.Errorf("CreateTransaction: expected %v, got %v", tt.wantCode, code)
			}
			_, err = h.ListBudgets(ctx, &ledgerv1.ListBudgetsRequest{UserId: 1})
			if code := status.Code(err); code != tt.wantCode {
				t.Errorf("ListBudgets: expected %v, got %v", tt.wantCode, code)
			}
		})
	}
}

func TestListTransactionsPassesFilter(t *testing.T) {
	fake := &fakeLedger{}
	h := NewHandler(fake)

	_, err := h.ListTransactions(context.Background(), &ledgerv1.ListTransactionsRequest{
		UserId: 1, From: "2025-09-01", To: "2025-09-30", Category: "food",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := domain.TransactionFilter{From: "2025-09-01", To: "2025-09-30", Category: "food"}
	if fake.filter != want {
		t.Errorf("expected filter %+v, got %+v", want, fake.filter)
	}
}

func TestSetAndListBudgets(t *testing.T) {
	h := NewHandler(&fakeLedger{})
	ctx := context.Background()

	set, err := h.SetBudget(ctx, &ledgerv1.SetBudgetRequest{UserId: 1, Category: " Food ", Limit: 500000})
	if err != nil {
		t.Fatalf("set budget: %v", err)
	}
	if set.GetBudget().GetCategory() != "food" || set.GetBudget().GetLimit() != 500000 {
		t.Errorf("unexpected saved budget: %v", set.GetBudget())
	}

	list, err := h.ListBudgets(ctx, &ledgerv1.ListBudgetsRequest{UserId: 1})
	if err != nil {
		t.Fatalf("list budgets: %v", err)
	}
	if len(list.GetBudgets()) != 1 {
		t.Errorf("expected 1 budget, got %v", list.GetBudgets())
	}
}

func TestGetReportSummary(t *testing.T) {
	h := NewHandler(&fakeLedger{})

	resp, err := h.GetReportSummary(context.Background(), &ledgerv1.GetReportSummaryRequest{
		UserId: 1, From: "2025-09-01", To: "2025-09-30",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.GetFrom() != "2025-09-01" || resp.GetTo() != "2025-09-30" || resp.GetMonths() != 1 || resp.GetTotal() != 75050 {
		t.Errorf("unexpected report header: %v", resp)
	}
	cats := resp.GetCategories()
	if len(cats) != 2 {
		t.Fatalf("expected 2 categories, got %v", cats)
	}
	if c := cats[0]; c.GetCategory() != "food" || c.GetSpent() != 45050 || !c.GetHasBudget() || c.GetLimit() != 100000 || c.GetPercent() != 45.05 {
		t.Errorf("unexpected food summary: %v", c)
	}
	if c := cats[1]; c.GetCategory() != "taxi" || c.GetHasBudget() || c.GetLimit() != 0 {
		t.Errorf("unexpected taxi summary: %v", c)
	}
}

func TestExportTransactions(t *testing.T) {
	h := NewHandler(&fakeLedger{})

	resp, err := h.ExportTransactions(context.Background(), &ledgerv1.ExportTransactionsRequest{
		UserId: 1, From: "2025-09-01", To: "2025-09-30",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if string(resp.GetCsv()) != "date,amount,category,description\n" {
		t.Errorf("unexpected csv: %q", resp.GetCsv())
	}

	h = NewHandler(&fakeLedger{err: &domain.ValidationError{Message: "from must not be after to"}})
	_, err = h.ExportTransactions(context.Background(), &ledgerv1.ExportTransactionsRequest{UserId: 1})
	if status.Code(err) != codes.InvalidArgument {
		t.Errorf("expected InvalidArgument, got %v", err)
	}
}

func TestImportTransactions(t *testing.T) {
	fake := &fakeLedger{}
	h := NewHandler(fake)

	data := []byte("date,amount,category,description\n")
	resp, err := h.ImportTransactions(context.Background(), &ledgerv1.ImportTransactionsRequest{UserId: 1, Csv: data})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if fake.importUserID != 1 || string(fake.importData) != string(data) {
		t.Errorf("expected csv of user 1 to be passed to usecase, got user %d, data %q", fake.importUserID, fake.importData)
	}
	if resp.GetTotal() != 3 || resp.GetImported() != 2 || resp.GetFailed() != 1 {
		t.Errorf("unexpected counters: %v", resp)
	}
	if errs := resp.GetErrors(); len(errs) != 1 || errs[0].GetLine() != 3 || errs[0].GetError() != "invalid date" {
		t.Errorf("unexpected errors: %v", errs)
	}

	h = NewHandler(&fakeLedger{err: &domain.ValidationError{Message: "csv file is empty"}})
	_, err = h.ImportTransactions(context.Background(), &ledgerv1.ImportTransactionsRequest{UserId: 1})
	if status.Code(err) != codes.InvalidArgument {
		t.Errorf("expected InvalidArgument, got %v", err)
	}
}

func TestToStatus(t *testing.T) {
	tests := []struct {
		name        string
		err         error
		wantCode    codes.Code
		wantMessage string
	}{
		{"validation error", &domain.ValidationError{Message: "amount must be positive"}, codes.InvalidArgument, "amount must be positive"},
		{"wrapped validation error", fmt.Errorf("parse: %w", domain.ErrInvalidAmount), codes.InvalidArgument, "parse: invalid amount"},
		{"budget exceeded", domain.ErrBudgetExceeded, codes.FailedPrecondition, "budget exceeded"},
		{"budget not found", domain.ErrBudgetNotFound, codes.NotFound, "budget not found"},
		{"canceled", fmt.Errorf("query: %w", context.Canceled), codes.Canceled, "request canceled"},
		{"deadline", context.DeadlineExceeded, codes.DeadlineExceeded, "request timed out"},
		{"internal details are hidden", errors.New("pq: password authentication failed"), codes.Internal, "internal error"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			st := status.Convert(toStatus(context.Background(), tt.err))
			if st.Code() != tt.wantCode || st.Message() != tt.wantMessage {
				t.Errorf("expected %v %q, got %v %q", tt.wantCode, tt.wantMessage, st.Code(), st.Message())
			}
		})
	}
}

func TestRecoverInterceptor(t *testing.T) {
	info := &grpc.UnaryServerInfo{FullMethod: "/ledger.v1.LedgerService/ListBudgets"}
	panicking := func(context.Context, any) (any, error) { panic("boom") }

	_, err := recoverInterceptor(context.Background(), nil, info, panicking)
	if status.Code(err) != codes.Internal {
		t.Errorf("expected Internal after panic, got %v", err)
	}
}
