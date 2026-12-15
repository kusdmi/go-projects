package usecase

import (
	"context"
	"errors"
	"testing"
	"time"

	"example.com/finance/ledger/internal/domain"
)

func TestAddTransaction(t *testing.T) {
	food := domain.Budget{UserID: 1, Category: "food", Limit: 500000}

	tests := []struct {
		name      string
		budgets   []domain.Budget
		existing  []domain.Transaction
		tx        domain.Transaction
		wantErr   error
		wantSaved int
	}{
		{
			name:      "no budget for category",
			tx:        domain.Transaction{UserID: 1, Amount: 10000, Category: "food", Date: "2025-09-10"},
			wantSaved: 1,
		},
		{
			name:      "within budget",
			budgets:   []domain.Budget{food},
			existing:  []domain.Transaction{{UserID: 1, Amount: 150000, Category: "food", Date: "2025-09-01"}},
			tx:        domain.Transaction{UserID: 1, Amount: 350000, Category: "food", Date: "2025-09-10"},
			wantSaved: 2,
		},
		{
			name:      "budget exceeded",
			budgets:   []domain.Budget{food},
			existing:  []domain.Transaction{{UserID: 1, Amount: 150000, Category: "food", Date: "2025-09-01"}},
			tx:        domain.Transaction{UserID: 1, Amount: 350001, Category: "food", Date: "2025-09-11"},
			wantErr:   domain.ErrBudgetExceeded,
			wantSaved: 1,
		},
		{
			name:      "category is normalized before budget check",
			budgets:   []domain.Budget{food},
			existing:  []domain.Transaction{{UserID: 1, Amount: 450000, Category: "food", Date: "2025-09-01"}},
			tx:        domain.Transaction{UserID: 1, Amount: 100000, Category: "  Food ", Date: "2025-09-11"},
			wantErr:   domain.ErrBudgetExceeded,
			wantSaved: 1,
		},
		{
			name:      "spending of previous month is not counted",
			budgets:   []domain.Budget{food},
			existing:  []domain.Transaction{{UserID: 1, Amount: 450000, Category: "food", Date: "2025-08-31"}},
			tx:        domain.Transaction{UserID: 1, Amount: 100000, Category: "food", Date: "2025-09-01"},
			wantSaved: 2,
		},
		{
			name:      "spending later in the same month is counted",
			budgets:   []domain.Budget{food},
			existing:  []domain.Transaction{{UserID: 1, Amount: 450000, Category: "food", Date: "2025-09-30"}},
			tx:        domain.Transaction{UserID: 1, Amount: 100000, Category: "food", Date: "2025-09-01"},
			wantErr:   domain.ErrBudgetExceeded,
			wantSaved: 1,
		},
		{
			name:      "other category budget is ignored",
			budgets:   []domain.Budget{{UserID: 1, Category: "food", Limit: 100}},
			tx:        domain.Transaction{UserID: 1, Amount: 100000, Category: "taxi", Date: "2025-09-11"},
			wantSaved: 1,
		},
		{
			name:      "other user budget is ignored",
			budgets:   []domain.Budget{{UserID: 2, Category: "food", Limit: 100}},
			tx:        domain.Transaction{UserID: 1, Amount: 100000, Category: "food", Date: "2025-09-11"},
			wantSaved: 1,
		},
		{
			name:      "other user spending is ignored",
			budgets:   []domain.Budget{food},
			existing:  []domain.Transaction{{UserID: 2, Amount: 450000, Category: "food", Date: "2025-09-01"}},
			tx:        domain.Transaction{UserID: 1, Amount: 100000, Category: "food", Date: "2025-09-11"},
			wantSaved: 2,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			txs := &fakeTransactions{items: tt.existing, budgets: tt.budgets}
			svc := newService(&fakeBudgets{}, txs, Caches{})

			err := svc.AddTransaction(context.Background(), &tt.tx)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("expected error %v, got %v", tt.wantErr, err)
			}
			if len(txs.items) != tt.wantSaved {
				t.Errorf("expected %d saved transactions, got %d", tt.wantSaved, len(txs.items))
			}
			if err == nil && tt.tx.ID == 0 {
				t.Error("expected generated ID")
			}
		})
	}
}

func TestAddTransactionInvalid(t *testing.T) {
	tests := []struct {
		name string
		tx   domain.Transaction
	}{
		{"negative amount", domain.Transaction{UserID: 1, Amount: -1000, Category: "food", Date: "2025-09-01"}},
		{"no user", domain.Transaction{Amount: 1000, Category: "food", Date: "2025-09-10"}},
		{"blank category", domain.Transaction{UserID: 1, Amount: 1000, Category: "  ", Date: "2025-09-10"}},
		{"no date", domain.Transaction{UserID: 1, Amount: 1000, Category: "food"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			txs := &fakeTransactions{}
			svc := newService(&fakeBudgets{}, txs, Caches{})

			if err := svc.AddTransaction(context.Background(), &tt.tx); err == nil {
				t.Fatal("expected validation error, got nil")
			}
			if len(txs.items) != 0 {
				t.Errorf("invalid transaction must not be saved")
			}
		})
	}
}

func TestAddTransactionRepositoryError(t *testing.T) {
	dbErr := errors.New("connection refused")
	svc := newService(&fakeBudgets{}, &fakeTransactions{addErr: dbErr}, Caches{})

	err := svc.AddTransaction(context.Background(), &domain.Transaction{UserID: 1, Amount: 1000, Category: "food", Date: "2025-09-10"})
	if !errors.Is(err, dbErr) {
		t.Fatalf("expected wrapped db error, got %v", err)
	}
}

func TestListTransactionsFilter(t *testing.T) {
	tests := []struct {
		name    string
		in      domain.TransactionFilter
		want    domain.TransactionFilter
		wantErr bool
	}{
		{"no filter", domain.TransactionFilter{}, domain.TransactionFilter{}, false},
		{"category is normalized", domain.TransactionFilter{Category: "  Food "}, domain.TransactionFilter{Category: "food"}, false},
		{"period", domain.TransactionFilter{From: "2025-09-01", To: "2025-09-30"}, domain.TransactionFilter{From: "2025-09-01", To: "2025-09-30"}, false},
		{"from after to", domain.TransactionFilter{From: "2025-09-30", To: "2025-09-01"}, domain.TransactionFilter{}, true},
		{"bad date", domain.TransactionFilter{To: "30.09.2025"}, domain.TransactionFilter{}, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			txs := &fakeTransactions{}
			svc := newService(&fakeBudgets{}, txs, Caches{})

			_, err := svc.ListTransactions(context.Background(), 1, tt.in)
			if tt.wantErr {
				var ve *domain.ValidationError
				if !errors.As(err, &ve) {
					t.Fatalf("expected validation error, got %v", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if txs.lastFilter != tt.want {
				t.Errorf("expected repository filter %+v, got %+v", tt.want, txs.lastFilter)
			}
		})
	}
}

func TestAddTransactionInvalidatesReports(t *testing.T) {
	tests := []struct {
		name      string
		budgets   []domain.Budget
		wantErr   error
		wantCalls int
	}{
		{name: "saved transaction rebuilds report", wantCalls: 2},
		{
			name:      "rejected transaction keeps cache",
			budgets:   []domain.Budget{{UserID: 1, Category: "food", Limit: 100}},
			wantErr:   domain.ErrBudgetExceeded,
			wantCalls: 1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()
			txs := &fakeTransactions{budgets: tt.budgets}
			svc := newService(&fakeBudgets{}, txs, Caches{Reports: &fakeCache{}, ReportTTL: time.Minute})

			if _, err := svc.GetReportSummary(ctx, 1, "2025-09-01", "2025-09-30"); err != nil {
				t.Fatal(err)
			}
			if _, err := svc.GetReportSummary(ctx, 2, "2025-09-01", "2025-09-30"); err != nil {
				t.Fatal(err)
			}

			tx := domain.Transaction{UserID: 1, Amount: 10000, Category: "food", Date: "2025-09-10"}
			if err := svc.AddTransaction(ctx, &tx); !errors.Is(err, tt.wantErr) {
				t.Fatalf("AddTransaction() error = %v, want %v", err, tt.wantErr)
			}

			if _, err := svc.GetReportSummary(ctx, 1, "2025-09-01", "2025-09-30"); err != nil {
				t.Fatal(err)
			}
			if _, err := svc.GetReportSummary(ctx, 2, "2025-09-01", "2025-09-30"); err != nil {
				t.Fatal(err)
			}
			// Два первых отчёта посчитаны всегда, дальше пересчитывается только отчёт пользователя 1.
			if got := txs.summaryCalls - 2; got != tt.wantCalls-1 {
				t.Errorf("expected %d rebuilt reports after AddTransaction, got %d", tt.wantCalls-1, got)
			}
		})
	}
}
