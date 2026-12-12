package postgres

import (
	"context"
	"errors"
	"sync"
	"testing"

	"example.com/finance/ledger/internal/domain"
)

func noCheck(domain.Budget, int64) error { return nil }

func TestAddPassesMonthSpendingToCheck(t *testing.T) {
	db := openTestDB(t)
	budgets := NewBudgetRepository(db)
	repo := NewTransactionRepository(db)
	ctx := context.Background()

	if err := budgets.Set(ctx, domain.Budget{UserID: 1, Category: "food", Limit: 100000}); err != nil {
		t.Fatalf("set budget: %v", err)
	}
	existing := []domain.Transaction{
		{UserID: 1, Amount: 40000, Category: "food", Date: "2025-09-01"},
		{UserID: 1, Amount: 20000, Category: "food", Date: "2025-09-30"},
		{UserID: 1, Amount: 70000, Category: "food", Date: "2025-08-31"},
		{UserID: 1, Amount: 70000, Category: "food", Date: "2025-10-01"},
		{UserID: 1, Amount: 70000, Category: "taxi", Date: "2025-09-15"},
		{UserID: 2, Amount: 70000, Category: "food", Date: "2025-09-15"},
	}
	for i := range existing {
		if err := repo.Add(ctx, &existing[i], noCheck); err != nil {
			t.Fatalf("add transaction: %v", err)
		}
	}

	var gotBudget domain.Budget
	var gotSpent int64
	rejected := errors.New("rejected")
	tx := domain.Transaction{UserID: 1, Amount: 50000, Category: "food", Date: "2025-09-15"}
	err := repo.Add(ctx, &tx, func(b domain.Budget, spent int64) error {
		gotBudget, gotSpent = b, spent
		return rejected
	})
	if !errors.Is(err, rejected) {
		t.Fatalf("expected check error, got %v", err)
	}
	if gotBudget.Limit != 100000 || gotSpent != 60000 {
		t.Errorf("expected limit 100000 and september food spending 60000, got %+v and %d", gotBudget, gotSpent)
	}

	list, err := repo.List(ctx, 1, domain.TransactionFilter{})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(list) != 5 {
		t.Errorf("rejected transaction must not be saved, got %d transactions", len(list))
	}
}

func TestAddWithoutBudgetSkipsCheck(t *testing.T) {
	db := openTestDB(t)
	repo := NewTransactionRepository(db)

	tx := domain.Transaction{UserID: 1, Amount: 50000, Category: "food", Date: "2025-09-15"}
	err := repo.Add(context.Background(), &tx, func(domain.Budget, int64) error {
		t.Error("check must not be called without budget")
		return nil
	})
	if err != nil || tx.ID == 0 {
		t.Fatalf("expected saved transaction, got id %d, err %v", tx.ID, err)
	}
}

// Параллельные запросы не должны вместе превысить лимит: каждый следующий ждёт блокировку
// строки бюджета и видит траты тех, кто успел раньше.
func TestAddConcurrentRequestsRespectLimit(t *testing.T) {
	db := openTestDB(t)
	budgets := NewBudgetRepository(db)
	repo := NewTransactionRepository(db)
	ctx := context.Background()

	const (
		limit    = 10000
		amount   = 3000
		requests = 10
	)
	if err := budgets.Set(ctx, domain.Budget{UserID: 1, Category: "food", Limit: limit}); err != nil {
		t.Fatalf("set budget: %v", err)
	}

	var (
		wg       sync.WaitGroup
		start    = make(chan struct{})
		mu       sync.Mutex
		saved    int
		exceeded int
	)
	for range requests {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			tx := domain.Transaction{UserID: 1, Amount: amount, Category: "food", Date: "2025-09-15"}
			err := repo.Add(ctx, &tx, func(b domain.Budget, spent int64) error {
				return b.CheckSpending(spent, tx.Amount)
			})

			mu.Lock()
			defer mu.Unlock()
			switch {
			case err == nil:
				saved++
			case errors.Is(err, domain.ErrBudgetExceeded):
				exceeded++
			default:
				t.Errorf("unexpected error: %v", err)
			}
		}()
	}
	close(start)
	wg.Wait()

	if want := limit / amount; saved != want || exceeded != requests-want {
		t.Errorf("expected %d saved and %d rejected, got %d and %d", want, requests-want, saved, exceeded)
	}
	var total int64
	if err := db.QueryRow(`SELECT (SUM(amount) * 100)::bigint FROM expenses WHERE user_id = 1`).Scan(&total); err != nil {
		t.Fatalf("sum: %v", err)
	}
	if total > limit {
		t.Errorf("limit %d exceeded in database: %d", limit, total)
	}
}
