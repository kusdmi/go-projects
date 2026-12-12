package postgres

import (
	"context"
	"database/sql"
	"errors"
	"net/url"
	"os"
	"strings"
	"testing"

	"example.com/finance/ledger/internal/domain"
)

// openTestDB подключается к базе из TEST_POSTGRES_DSN, применяет миграции и очищает таблицы.
// Без переменной тест пропускается, а база без суффикса _test не принимается,
// чтобы случайно не очистить рабочую базу.
func openTestDB(t *testing.T) *sql.DB {
	t.Helper()

	dsn := os.Getenv("TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("TEST_POSTGRES_DSN is not set")
	}
	u, err := url.Parse(dsn)
	if err != nil {
		t.Fatalf("parse TEST_POSTGRES_DSN: %v", err)
	}
	if name := strings.TrimPrefix(u.Path, "/"); !strings.HasSuffix(name, "_test") {
		t.Fatalf("TEST_POSTGRES_DSN must point to a database ending with _test, got %q", name)
	}

	db, err := Open(context.Background(), dsn)
	if err != nil {
		t.Fatalf("open test db: %v", err)
	}
	t.Cleanup(func() { db.Close() })

	if err := Migrate(db); err != nil {
		t.Fatalf("migrate test db: %v", err)
	}

	if _, err := db.Exec("TRUNCATE TABLE expenses, budgets RESTART IDENTITY CASCADE"); err != nil {
		t.Fatalf("truncate tables: %v", err)
	}
	return db
}

func TestBudgetRepository(t *testing.T) {
	db := openTestDB(t)
	repo := NewBudgetRepository(db)
	ctx := context.Background()

	if _, err := repo.Get(ctx, "food"); !errors.Is(err, domain.ErrBudgetNotFound) {
		t.Fatalf("expected ErrBudgetNotFound, got %v", err)
	}

	if err := repo.Set(ctx, domain.Budget{Category: "food", Limit: 500000}); err != nil {
		t.Fatalf("set budget: %v", err)
	}
	if err := repo.Set(ctx, domain.Budget{Category: "food", Limit: 700050}); err != nil {
		t.Fatalf("upsert budget: %v", err)
	}

	b, err := repo.Get(ctx, "food")
	if err != nil {
		t.Fatalf("get budget: %v", err)
	}
	if b.Limit != 700050 {
		t.Errorf("expected limit 700050 after upsert, got %d", b.Limit)
	}

	budgets, err := repo.List(ctx)
	if err != nil {
		t.Fatalf("list budgets: %v", err)
	}
	if len(budgets) != 1 {
		t.Errorf("expected 1 budget, got %d", len(budgets))
	}
}

func TestTransactionRepository(t *testing.T) {
	db := openTestDB(t)
	repo := NewTransactionRepository(db)
	ctx := context.Background()

	txs := []domain.Transaction{
		{Amount: 150050, Category: "food", Description: "lunch", Date: "2025-09-10"},
		{Amount: 49950, Category: "food", Date: "2025-09-20"},
		{Amount: 30000, Category: "taxi", Date: "2025-10-01"},
	}
	for i := range txs {
		if err := repo.Add(ctx, &txs[i]); err != nil {
			t.Fatalf("add transaction: %v", err)
		}
		if txs[i].ID == 0 {
			t.Errorf("expected generated ID for transaction %d", i)
		}
	}

	list, err := repo.List(ctx)
	if err != nil {
		t.Fatalf("list transactions: %v", err)
	}
	if len(list) != len(txs) {
		t.Fatalf("expected %d transactions, got %d", len(txs), len(list))
	}
	if last := list[len(list)-1]; last.Amount != 150050 || last.Date != "2025-09-10" || last.Description != "lunch" {
		t.Errorf("unexpected oldest transaction: %+v", last)
	}

	spent, err := repo.CategorySpent(ctx, "food")
	if err != nil {
		t.Fatalf("category spent: %v", err)
	}
	if spent != 200000 {
		t.Errorf("expected food spent 200000, got %d", spent)
	}

	summary, err := repo.SummaryByCategory(ctx, "2025-09-01", "2025-09-30")
	if err != nil {
		t.Fatalf("summary: %v", err)
	}
	if len(summary) != 1 || summary["food"] != 200000 {
		t.Errorf("unexpected summary: %v", summary)
	}
}
