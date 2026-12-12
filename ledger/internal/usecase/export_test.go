package usecase

import (
	"context"
	"errors"
	"testing"

	"example.com/finance/ledger/internal/domain"
)

func TestExportTransactions(t *testing.T) {
	txs := &fakeTransactions{items: []domain.Transaction{
		{UserID: 1, Amount: 45050, Category: "food", Description: "lunch, with \"friends\"", Date: "2025-09-10"},
		{UserID: 1, Amount: 30000, Category: "taxi", Date: "2025-09-12"},
		{UserID: 1, Amount: 100, Category: "food", Date: "2025-10-01"},
		{UserID: 2, Amount: 99900, Category: "food", Date: "2025-09-15"},
	}}
	svc := New(&fakeBudgets{}, txs, &fakeCache{}, 0)

	got, err := svc.ExportTransactions(context.Background(), 1, "2025-09-01", "2025-09-30")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := "date,amount,category,description\n" +
		"2025-09-10,450.50,food,\"lunch, with \"\"friends\"\"\"\n" +
		"2025-09-12,300.00,taxi,\n"
	if string(got) != want {
		t.Errorf("unexpected csv:\n%s\nwant:\n%s", got, want)
	}
}

func TestExportTransactionsEmpty(t *testing.T) {
	svc := New(&fakeBudgets{}, &fakeTransactions{}, &fakeCache{}, 0)

	got, err := svc.ExportTransactions(context.Background(), 1, "2025-09-01", "2025-09-30")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if string(got) != "date,amount,category,description\n" {
		t.Errorf("expected only header, got %q", got)
	}
}

func TestExportTransactionsErrors(t *testing.T) {
	dbErr := errors.New("connection refused")
	tests := []struct {
		name     string
		userID   int64
		from, to string
		repoErr  error
		check    func(error) bool
	}{
		{"no user", 0, "2025-09-01", "2025-09-30", nil, func(err error) bool { return errors.Is(err, domain.ErrUserRequired) }},
		{"from after to", 1, "2025-09-30", "2025-09-01", nil, func(err error) bool {
			var ve *domain.ValidationError
			return errors.As(err, &ve)
		}},
		{"repository error", 1, "2025-09-01", "2025-09-30", dbErr, func(err error) bool { return errors.Is(err, dbErr) }},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := New(&fakeBudgets{}, &fakeTransactions{addErr: tt.repoErr}, &fakeCache{}, 0)
			if _, err := svc.ExportTransactions(context.Background(), tt.userID, tt.from, tt.to); !tt.check(err) {
				t.Errorf("unexpected error: %v", err)
			}
		})
	}
}
