package usecase

import (
	"context"
	"path"
	"sort"
	"time"

	"example.com/finance/ledger/internal/domain"
)

type fakeBudgets struct {
	items     []domain.Budget
	err       error
	listCalls int
}

func (f *fakeBudgets) Set(_ context.Context, b domain.Budget) error {
	f.items = append(f.items, b)
	return f.err
}

func (f *fakeBudgets) Get(_ context.Context, userID int64, category string) (domain.Budget, error) {
	if f.err != nil {
		return domain.Budget{}, f.err
	}
	for _, b := range f.items {
		if b.UserID == userID && b.Category == category {
			return b, nil
		}
	}
	return domain.Budget{}, domain.ErrBudgetNotFound
}

func (f *fakeBudgets) List(_ context.Context, userID int64) ([]domain.Budget, error) {
	f.listCalls++
	var res []domain.Budget
	for _, b := range f.items {
		if b.UserID == userID {
			res = append(res, b)
		}
	}
	return res, f.err
}

type fakeTransactions struct {
	items        []domain.Transaction
	budgets      []domain.Budget
	addErr       error
	lastFilter   domain.TransactionFilter
	summary      map[string]int64
	summaryCalls int
}

// Add повторяет контракт репозитория: проверка бюджета по тратам за месяц даты транзакции.
func (f *fakeTransactions) Add(_ context.Context, tx *domain.Transaction, check func(domain.Budget, int64) error) error {
	if f.addErr != nil {
		return f.addErr
	}
	for _, b := range f.budgets {
		if b.UserID != tx.UserID || b.Category != tx.Category {
			continue
		}
		var spent int64
		for _, old := range f.items {
			if old.UserID == tx.UserID && old.Category == tx.Category && old.Date[:7] == tx.Date[:7] {
				spent += old.Amount
			}
		}
		if err := check(b, spent); err != nil {
			return err
		}
	}
	tx.ID = int64(len(f.items) + 1)
	f.items = append(f.items, *tx)
	return nil
}

func (f *fakeTransactions) List(_ context.Context, userID int64, filter domain.TransactionFilter) ([]domain.Transaction, error) {
	f.lastFilter = filter
	var res []domain.Transaction
	for _, tx := range f.items {
		if tx.UserID == userID {
			res = append(res, tx)
		}
	}
	return res, nil
}

func (f *fakeTransactions) ListByPeriod(_ context.Context, userID int64, from, to string) ([]domain.Transaction, error) {
	var res []domain.Transaction
	for _, tx := range f.items {
		if tx.UserID == userID && tx.Date >= from && tx.Date <= to {
			res = append(res, tx)
		}
	}
	return res, f.addErr
}

func (f *fakeTransactions) SummaryByCategory(context.Context, int64, string, string) (map[string]int64, error) {
	f.summaryCalls++
	return f.summary, nil
}

type fakeCache struct {
	data    map[string][]byte
	ttl     time.Duration
	getErr  error
	deleted []string
}

func (f *fakeCache) Get(_ context.Context, key string) ([]byte, bool, error) {
	if f.getErr != nil {
		return nil, false, f.getErr
	}
	v, ok := f.data[key]
	return v, ok, nil
}

func (f *fakeCache) Set(_ context.Context, key string, value []byte, ttl time.Duration) error {
	if f.data == nil {
		f.data = make(map[string][]byte)
	}
	f.data[key] = value
	f.ttl = ttl
	return nil
}

func (f *fakeCache) Delete(_ context.Context, keys ...string) error {
	for _, k := range keys {
		delete(f.data, k)
		f.deleted = append(f.deleted, k)
	}
	return nil
}

func (f *fakeCache) DeleteMatch(ctx context.Context, pattern string) ([]string, error) {
	var keys []string
	for k := range f.data {
		if ok, _ := path.Match(pattern, k); ok {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	return keys, f.Delete(ctx, keys...)
}
