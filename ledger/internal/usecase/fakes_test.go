package usecase

import (
	"context"
	"time"

	"example.com/finance/ledger/internal/domain"
)

type fakeBudgets struct {
	items []domain.Budget
	err   error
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
	summary      map[string]int64
	summaryCalls int
}

func (f *fakeTransactions) Add(_ context.Context, tx *domain.Transaction) error {
	tx.ID = int64(len(f.items) + 1)
	f.items = append(f.items, *tx)
	return nil
}

func (f *fakeTransactions) List(_ context.Context, userID int64) ([]domain.Transaction, error) {
	var res []domain.Transaction
	for _, tx := range f.items {
		if tx.UserID == userID {
			res = append(res, tx)
		}
	}
	return res, nil
}

func (f *fakeTransactions) CategorySpent(_ context.Context, userID int64, category string) (int64, error) {
	var spent int64
	for _, tx := range f.items {
		if tx.UserID == userID && tx.Category == category {
			spent += tx.Amount
		}
	}
	return spent, nil
}

func (f *fakeTransactions) SummaryByCategory(context.Context, int64, string, string) (map[string]int64, error) {
	f.summaryCalls++
	return f.summary, nil
}

type fakeCache struct {
	data   map[string][]byte
	ttl    time.Duration
	getErr error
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
