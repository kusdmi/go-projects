package usecase

import (
	"context"
	"testing"

	"example.com/finance/ledger/internal/domain"
)

func TestSetBudget(t *testing.T) {
	tests := []struct {
		name      string
		in        domain.Budget
		want      string
		wantErr   bool
		wantSaved int
	}{
		{"normalizes category", domain.Budget{UserID: 1, Category: "  Food ", Limit: 500000}, "food", false, 1},
		{"invalid limit", domain.Budget{UserID: 1, Category: "food", Limit: 0}, "", true, 0},
		{"blank category", domain.Budget{UserID: 1, Category: "  ", Limit: 500000}, "", true, 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			budgets := &fakeBudgets{}
			svc := New(budgets, &fakeTransactions{}, &fakeCache{}, 0)

			got, err := svc.SetBudget(context.Background(), tt.in)
			if (err != nil) != tt.wantErr {
				t.Fatalf("SetBudget() error = %v, wantErr %v", err, tt.wantErr)
			}
			if got.Category != tt.want {
				t.Errorf("expected category %q, got %q", tt.want, got.Category)
			}
			if len(budgets.items) != tt.wantSaved {
				t.Errorf("expected %d saved budgets, got %d", tt.wantSaved, len(budgets.items))
			}
		})
	}
}
