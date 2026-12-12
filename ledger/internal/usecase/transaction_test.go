package usecase

import (
	"context"
	"errors"
	"testing"

	"example.com/finance/ledger/internal/domain"
)

func TestAddTransaction(t *testing.T) {
	tests := []struct {
		name      string
		budgets   map[string]domain.Budget
		existing  []domain.Transaction
		tx        domain.Transaction
		wantErr   error
		wantSaved int
	}{
		{
			name:      "no budget for category",
			tx:        domain.Transaction{Amount: 100, Category: "food", Date: "2025-09-10"},
			wantSaved: 1,
		},
		{
			name:      "within budget",
			budgets:   map[string]domain.Budget{"food": {Category: "food", Limit: 5000}},
			existing:  []domain.Transaction{{Amount: 1500, Category: "food"}},
			tx:        domain.Transaction{Amount: 3500, Category: "food", Date: "2025-09-10"},
			wantSaved: 2,
		},
		{
			name:      "budget exceeded",
			budgets:   map[string]domain.Budget{"food": {Category: "food", Limit: 5000}},
			existing:  []domain.Transaction{{Amount: 1500, Category: "food"}},
			tx:        domain.Transaction{Amount: 4000, Category: "food", Date: "2025-09-11"},
			wantErr:   domain.ErrBudgetExceeded,
			wantSaved: 1,
		},
		{
			name:      "other category budget is ignored",
			budgets:   map[string]domain.Budget{"food": {Category: "food", Limit: 100}},
			tx:        domain.Transaction{Amount: 1000, Category: "taxi", Date: "2025-09-11"},
			wantSaved: 1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			txs := &fakeTransactions{items: tt.existing}
			svc := New(&fakeBudgets{items: tt.budgets}, txs, &fakeCache{}, 0)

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
	txs := &fakeTransactions{}
	svc := New(&fakeBudgets{}, txs, &fakeCache{}, 0)

	err := svc.AddTransaction(context.Background(), &domain.Transaction{Amount: -10, Category: "food"})
	if err == nil {
		t.Fatal("expected validation error, got nil")
	}
	if len(txs.items) != 0 {
		t.Errorf("invalid transaction must not be saved")
	}
}

func TestAddTransactionBudgetLookupError(t *testing.T) {
	dbErr := errors.New("connection refused")
	svc := New(&fakeBudgets{err: dbErr}, &fakeTransactions{}, &fakeCache{}, 0)

	err := svc.AddTransaction(context.Background(), &domain.Transaction{Amount: 10, Category: "food"})
	if !errors.Is(err, dbErr) {
		t.Fatalf("expected wrapped db error, got %v", err)
	}
}
