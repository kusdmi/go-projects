package postgres

import (
	"context"
	"errors"
	"testing"

	"example.com/finance/ledger/internal/domain"
)

func budgetCheck(tx domain.Transaction, b domain.Budget, spent int64) error {
	return b.CheckSpending(spent, tx.Amount)
}

func TestAddBatchChecksBudgetWithRowsOfSameBatch(t *testing.T) {
	db := openTestDB(t)
	budgets := NewBudgetRepository(db)
	repo := NewTransactionRepository(db)
	snap := NewSnapshotRepository(db)
	ctx := context.Background()

	if err := budgets.Set(ctx, domain.Budget{UserID: 1, Category: "food", Limit: 100000}); err != nil {
		t.Fatal(err)
	}
	if err := repo.Add(ctx, &domain.Transaction{UserID: 1, Amount: 30000, Category: "food", Date: "2025-09-01"}, noCheck); err != nil {
		t.Fatal(err)
	}

	batch := []domain.Transaction{
		{Amount: 50000, Category: "food", Date: "2025-09-02"},
		{Amount: 30000, Category: "food", Date: "2025-09-03"}, // 300 + 500 + 300 > 1000
		{Amount: 20000, Category: "food", Date: "2025-09-04"}, // 300 + 500 + 200 = 1000
		{Amount: 99999, Category: "taxi", Date: "2025-09-05"}, // без бюджета
		{Amount: 90000, Category: "food", Date: "2025-10-01"}, // другой месяц
	}
	rejected, err := repo.AddBatch(ctx, 1, batch, budgetCheck)
	if err != nil {
		t.Fatalf("add batch: %v", err)
	}
	for i, err := range rejected {
		if want := i == 1; (err != nil) != want {
			t.Errorf("row %d: rejected = %v, want rejected %v", i, err, want)
		}
	}
	if !errors.Is(rejected[1], domain.ErrBudgetExceeded) {
		t.Errorf("expected budget exceeded for row 1, got %v", rejected[1])
	}
	if batch[0].ID == 0 || batch[0].UserID != 1 || batch[0].CreatedAt.IsZero() {
		t.Errorf("saved transaction must get id, user and created_at, got %+v", batch[0])
	}

	list, err := repo.List(ctx, 1, domain.TransactionFilter{})
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 5 {
		t.Errorf("expected 1 old and 4 imported transactions, got %d", len(list))
	}

	// Бюджет — 1, Add — 2, весь импорт — 3.
	if v, err := snap.Version(ctx, 1); err != nil || v != 3 {
		t.Errorf("expected version 3 after one batch, got %d (%v)", v, err)
	}
}

func TestAddBatchNothingSavedKeepsVersion(t *testing.T) {
	db := openTestDB(t)
	budgets := NewBudgetRepository(db)
	repo := NewTransactionRepository(db)
	snap := NewSnapshotRepository(db)
	ctx := context.Background()

	if err := budgets.Set(ctx, domain.Budget{UserID: 1, Category: "food", Limit: 100}); err != nil {
		t.Fatal(err)
	}
	batch := []domain.Transaction{
		{Amount: 500, Category: "food", Date: "2025-09-01"},
		{Amount: 700, Category: "food", Date: "2025-09-02"},
	}
	rejected, err := repo.AddBatch(ctx, 1, batch, budgetCheck)
	if err != nil {
		t.Fatalf("add batch: %v", err)
	}
	if rejected[0] == nil || rejected[1] == nil {
		t.Errorf("expected both rows rejected, got %v", rejected)
	}
	if v, err := snap.Version(ctx, 1); err != nil || v != 1 {
		t.Errorf("expected version to stay 1, got %d (%v)", v, err)
	}
}

// Запрос клиента отменяется посреди импорта: следующий запрос в транзакции БД падает,
// и уже вставленная первая строка откатывается вместе со всем импортом.
func TestAddBatchRollsBackOnDBError(t *testing.T) {
	db := openTestDB(t)
	budgets := NewBudgetRepository(db)
	repo := NewTransactionRepository(db)
	snap := NewSnapshotRepository(db)

	if err := budgets.Set(context.Background(), domain.Budget{UserID: 1, Category: "food", Limit: 100000}); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	calls := 0
	check := func(tx domain.Transaction, b domain.Budget, spent int64) error {
		calls++
		if calls == 2 {
			cancel()
		}
		return nil
	}
	batch := []domain.Transaction{
		{Amount: 100, Category: "food", Date: "2025-09-01"},
		{Amount: 100, Category: "food", Date: "2025-09-02"},
		{Amount: 100, Category: "food", Date: "2025-09-03"},
	}
	if _, err := repo.AddBatch(ctx, 1, batch, check); err == nil {
		t.Fatal("expected error after context cancel")
	}

	list, err := repo.List(context.Background(), 1, domain.TransactionFilter{})
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 0 {
		t.Errorf("expected nothing saved, got %+v", list)
	}
	if v, err := snap.Version(context.Background(), 1); err != nil || v != 1 {
		t.Errorf("expected version to stay 1, got %d (%v)", v, err)
	}
}
