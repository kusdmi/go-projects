package usecase

import (
	"context"
	"errors"
	"testing"

	"example.com/finance/ledger/internal/domain"
)

func TestReadMethodsRequireUser(t *testing.T) {
	ctx := context.Background()
	txs := &fakeTransactions{}
	svc := New(&fakeBudgets{}, txs, &fakeCache{}, 0)

	tests := []struct {
		name string
		call func() error
	}{
		{"list transactions", func() error { _, err := svc.ListTransactions(ctx, 0, domain.TransactionFilter{}); return err }},
		{"list budgets", func() error { _, err := svc.ListBudgets(ctx, 0); return err }},
		{"report summary", func() error { _, err := svc.GetReportSummary(ctx, -1, "2025-09-01", "2025-09-30"); return err }},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := tt.call(); !errors.Is(err, domain.ErrUserRequired) {
				t.Errorf("expected ErrUserRequired, got %v", err)
			}
		})
	}
	if txs.summaryCalls != 0 {
		t.Error("report must not be built without user")
	}
}
