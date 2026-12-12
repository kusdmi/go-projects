package usecase

import (
	"context"
	"time"

	"example.com/finance/ledger/internal/domain"
)

type fakeBudgets struct {
	items map[string]domain.Budget
	err   error
}

func (f *fakeBudgets) Set(_ context.Context, b domain.Budget) error {
	if f.items == nil {
		f.items = make(map[string]domain.Budget)
	}
	f.items[b.Category] = b
	return f.err
}

func (f *fakeBudgets) Get(_ context.Context, category string) (domain.Budget, error) {
	if f.err != nil {
		return domain.Budget{}, f.err
	}
	b, ok := f.items[category]
	if !ok {
		return domain.Budget{}, domain.ErrBudgetNotFound
	}
	return b, nil
}

func (f *fakeBudgets) List(context.Context) ([]domain.Budget, error) {
	var res []domain.Budget
	for _, b := range f.items {
		res = append(res, b)
	}
	return res, f.err
}

type fakeTransactions struct {
	items        []domain.Transaction
	summary      map[string]float64
	summaryCalls int
}

func (f *fakeTransactions) Add(_ context.Context, tx *domain.Transaction) error {
	tx.ID = len(f.items) + 1
	f.items = append(f.items, *tx)
	return nil
}

func (f *fakeTransactions) List(context.Context) ([]domain.Transaction, error) {
	return f.items, nil
}

func (f *fakeTransactions) CategorySpent(_ context.Context, category string) (float64, error) {
	var spent float64
	for _, tx := range f.items {
		if tx.Category == category {
			spent += tx.Amount
		}
	}
	return spent, nil
}

func (f *fakeTransactions) SummaryByCategory(context.Context, string, string) (map[string]float64, error) {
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
