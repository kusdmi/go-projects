package postgres

import (
	"context"
	"database/sql"
	"errors"
	"net/url"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/pressly/goose/v3"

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

	if _, err := db.Exec("TRUNCATE TABLE expenses, budgets, cache_versions RESTART IDENTITY CASCADE"); err != nil {
		t.Fatalf("truncate tables: %v", err)
	}
	return db
}

func TestBudgetRepository(t *testing.T) {
	db := openTestDB(t)
	repo := NewBudgetRepository(db)
	ctx := context.Background()

	if _, err := repo.Get(ctx, 1, "food"); !errors.Is(err, domain.ErrBudgetNotFound) {
		t.Fatalf("expected ErrBudgetNotFound, got %v", err)
	}

	if err := repo.Set(ctx, domain.Budget{UserID: 1, Category: "food", Limit: 500000}); err != nil {
		t.Fatalf("set budget: %v", err)
	}
	if err := repo.Set(ctx, domain.Budget{UserID: 1, Category: "food", Limit: 700050}); err != nil {
		t.Fatalf("upsert budget: %v", err)
	}
	if err := repo.Set(ctx, domain.Budget{UserID: 2, Category: "food", Limit: 100}); err != nil {
		t.Fatalf("set budget of another user: %v", err)
	}

	b, err := repo.Get(ctx, 1, "food")
	if err != nil {
		t.Fatalf("get budget: %v", err)
	}
	if b.Limit != 700050 || b.UserID != 1 {
		t.Errorf("expected user 1 limit 700050 after upsert, got %+v", b)
	}

	budgets, err := repo.List(ctx, 1)
	if err != nil {
		t.Fatalf("list budgets: %v", err)
	}
	if len(budgets) != 1 {
		t.Errorf("expected 1 budget of user 1, got %d", len(budgets))
	}
}

func TestTransactionRepository(t *testing.T) {
	db := openTestDB(t)
	repo := NewTransactionRepository(db)
	ctx := context.Background()

	txs := []domain.Transaction{
		{UserID: 1, Amount: 150050, Category: "food", Description: "lunch", Date: "2025-09-10"},
		{UserID: 1, Amount: 49950, Category: "food", Date: "2025-09-20"},
		{UserID: 1, Amount: 30000, Category: "taxi", Date: "2025-10-01"},
		{UserID: 2, Amount: 99900, Category: "food", Date: "2025-09-15"},
	}
	for i := range txs {
		if err := repo.Add(ctx, &txs[i], noCheck); err != nil {
			t.Fatalf("add transaction: %v", err)
		}
		if txs[i].ID == 0 || txs[i].CreatedAt.IsZero() {
			t.Errorf("expected generated ID and created_at for transaction %d, got %+v", i, txs[i])
		}
	}

	list, err := repo.List(ctx, 1, domain.TransactionFilter{})
	if err != nil {
		t.Fatalf("list transactions: %v", err)
	}
	if len(list) != 3 {
		t.Fatalf("expected 3 transactions of user 1, got %d", len(list))
	}
	if last := list[len(list)-1]; last.Amount != 150050 || last.Date != "2025-09-10" || last.Description != "lunch" {
		t.Errorf("unexpected oldest transaction: %+v", last)
	}

	filters := []struct {
		name    string
		f       domain.TransactionFilter
		wantIDs []int64
	}{
		{"from", domain.TransactionFilter{From: "2025-09-20"}, []int64{txs[2].ID, txs[1].ID}},
		{"to", domain.TransactionFilter{To: "2025-09-20"}, []int64{txs[1].ID, txs[0].ID}},
		{"period", domain.TransactionFilter{From: "2025-09-11", To: "2025-09-30"}, []int64{txs[1].ID}},
		{"category", domain.TransactionFilter{Category: "taxi"}, []int64{txs[2].ID}},
		{"category and period", domain.TransactionFilter{From: "2025-09-01", To: "2025-09-30", Category: "food"}, []int64{txs[1].ID, txs[0].ID}},
		{"nothing matches", domain.TransactionFilter{Category: "cinema"}, nil},
	}
	for _, tt := range filters {
		t.Run(tt.name, func(t *testing.T) {
			got, err := repo.List(ctx, 1, tt.f)
			if err != nil {
				t.Fatalf("list: %v", err)
			}
			var ids []int64
			for _, tx := range got {
				ids = append(ids, tx.ID)
			}
			if !reflect.DeepEqual(ids, tt.wantIDs) {
				t.Errorf("expected ids %v, got %v", tt.wantIDs, ids)
			}
		})
	}

	period, err := repo.ListByPeriod(ctx, 1, "2025-09-01", "2025-09-30")
	if err != nil {
		t.Fatalf("list by period: %v", err)
	}
	if len(period) != 2 || period[0].Date != "2025-09-10" || period[1].Date != "2025-09-20" {
		t.Errorf("expected two september transactions of user 1 in date order, got %+v", period)
	}

	summary, err := repo.SummaryByCategory(ctx, 1, "2025-09-01", "2025-09-30")
	if err != nil {
		t.Fatalf("summary: %v", err)
	}
	if len(summary) != 1 || summary["food"] != 200000 {
		t.Errorf("unexpected summary: %v", summary)
	}
}

// Миграция 00003 должна накатываться на базу, где уже есть строки, и откатываться обратно.
func TestMigrationAddUserIDKeepsExistingRows(t *testing.T) {
	db := openTestDB(t)
	ctx := context.Background()

	if err := goose.DownTo(db, ".", 2); err != nil {
		t.Fatalf("migrate down to 2: %v", err)
	}
	t.Cleanup(func() {
		if err := Migrate(db); err != nil {
			t.Errorf("migrate back up: %v", err)
		}
	})

	if _, err := db.Exec(`INSERT INTO budgets (category, limit_amount) VALUES ('food', 1000)`); err != nil {
		t.Fatalf("insert old budget: %v", err)
	}
	if _, err := db.Exec(`INSERT INTO expenses (amount, category, date) VALUES (100, 'food', '2025-09-01')`); err != nil {
		t.Fatalf("insert old expense: %v", err)
	}

	if err := Migrate(db); err != nil {
		t.Fatalf("migrate up with existing rows: %v", err)
	}

	var userID int64
	var createdAt time.Time
	if err := db.QueryRow(`SELECT user_id, created_at FROM expenses`).Scan(&userID, &createdAt); err != nil {
		t.Fatalf("select old expense: %v", err)
	}
	if userID != 0 || createdAt.IsZero() {
		t.Errorf("old expense: expected user_id 0 and created_at set, got %d, %v", userID, createdAt)
	}
	if err := db.QueryRow(`SELECT user_id FROM budgets`).Scan(&userID); err != nil {
		t.Fatalf("select old budget: %v", err)
	}
	if userID != 0 {
		t.Errorf("old budget: expected user_id 0, got %d", userID)
	}

	repo := NewBudgetRepository(db)
	if err := repo.Set(ctx, domain.Budget{UserID: 1, Category: "food", Limit: 500000}); err != nil {
		t.Errorf("new user must be able to have the same category as old rows: %v", err)
	}
}
