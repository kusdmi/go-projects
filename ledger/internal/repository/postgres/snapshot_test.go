package postgres

import (
	"context"
	"errors"
	"testing"

	"example.com/finance/ledger/internal/domain"
)

func TestWritesBumpVersion(t *testing.T) {
	db := openTestDB(t)
	budgets := NewBudgetRepository(db)
	txs := NewTransactionRepository(db)
	snap := NewSnapshotRepository(db)
	ctx := context.Background()

	mustVersion := func(userID, want int64) {
		t.Helper()
		got, err := snap.Version(ctx, userID)
		if err != nil {
			t.Fatalf("version: %v", err)
		}
		if got != want {
			t.Errorf("user %d: expected version %d, got %d", userID, want, got)
		}
	}

	mustVersion(1, 0)
	if err := budgets.Set(ctx, domain.Budget{UserID: 1, Category: "food", Limit: 100000}); err != nil {
		t.Fatal(err)
	}
	mustVersion(1, 1)
	if err := txs.Add(ctx, &domain.Transaction{UserID: 1, Amount: 500, Category: "food", Date: "2025-09-10"}, noCheck); err != nil {
		t.Fatal(err)
	}
	mustVersion(1, 2)
	mustVersion(2, 0)

	over := domain.Transaction{UserID: 1, Amount: 100000, Category: "food", Date: "2025-09-11"}
	err := txs.Add(ctx, &over, func(b domain.Budget, spent int64) error {
		return b.CheckSpending(spent, over.Amount)
	})
	if !errors.Is(err, domain.ErrBudgetExceeded) {
		t.Fatalf("expected budget exceeded, got %v", err)
	}
	mustVersion(1, 2)
}

func TestSnapshotRepository(t *testing.T) {
	db := openTestDB(t)
	budgets := NewBudgetRepository(db)
	txs := NewTransactionRepository(db)
	snap := NewSnapshotRepository(db)
	ctx := context.Background()

	if err := budgets.Set(ctx, domain.Budget{UserID: 1, Category: "food", Limit: 100000}); err != nil {
		t.Fatal(err)
	}
	if err := budgets.Set(ctx, domain.Budget{UserID: 2, Category: "taxi", Limit: 100}); err != nil {
		t.Fatal(err)
	}
	for _, tx := range []domain.Transaction{
		{UserID: 1, Amount: 150050, Category: "food", Date: "2025-09-10"},
		{UserID: 1, Amount: 49950, Category: "food", Date: "2025-09-20"},
		{UserID: 1, Amount: 30000, Category: "taxi", Date: "2025-10-01"},
		{UserID: 2, Amount: 99900, Category: "food", Date: "2025-09-15"},
	} {
		if err := txs.Add(ctx, &tx, noCheck); err != nil {
			t.Fatal(err)
		}
	}

	data, err := snap.ReportData(ctx, 1, "2025-09-01", "2025-09-30")
	if err != nil {
		t.Fatalf("report data: %v", err)
	}
	if data.Version != 4 {
		t.Errorf("expected version 4, got %d", data.Version)
	}
	if len(data.Spent) != 1 || data.Spent["food"] != 200000 {
		t.Errorf("unexpected spent: %v", data.Spent)
	}
	if len(data.Budgets) != 1 || data.Budgets[0].Category != "food" || data.Budgets[0].Limit != 100000 {
		t.Errorf("unexpected budgets: %+v", data.Budgets)
	}

	list, err := snap.BudgetList(ctx, 2)
	if err != nil {
		t.Fatalf("budget list: %v", err)
	}
	if list.Version != 2 || len(list.Budgets) != 1 || list.Budgets[0].Category != "taxi" {
		t.Errorf("unexpected budget list of user 2: %+v", list)
	}
}
