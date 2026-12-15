package usecase

import (
	"context"
	"time"

	"example.com/finance/ledger/internal/domain"
)

// newService собирает сервис на фейках. Снимки читаются из тех же фейков бюджетов и транзакций.
func newService(budgets *fakeBudgets, txs *fakeTransactions, caches Caches) *Service {
	return New(budgets, txs, &fakeSnapshots{budgets: budgets, txs: txs}, caches)
}

type fakeBudgets struct {
	items     []domain.Budget
	err       error
	listCalls int
	writes    map[int64]int64
}

func (f *fakeBudgets) Set(_ context.Context, b domain.Budget) error {
	if f.err != nil {
		return f.err
	}
	f.items = append(f.items, b)
	f.writes = bump(f.writes, b.UserID)
	return nil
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

func (f *fakeBudgets) list(userID int64) ([]domain.Budget, error) {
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
	writes       map[int64]int64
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
	f.writes = bump(f.writes, tx.UserID)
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

func bump(writes map[int64]int64, userID int64) map[int64]int64 {
	if writes == nil {
		writes = make(map[int64]int64)
	}
	writes[userID]++
	return writes
}

// fakeSnapshots считает версией данных пользователя число его успешных записей в фейки,
// как репозиторий, который увеличивает версию в каждой транзакции записи.
type fakeSnapshots struct {
	budgets *fakeBudgets
	txs     *fakeTransactions
	err     error
}

func (f *fakeSnapshots) Version(_ context.Context, userID int64) (int64, error) {
	return f.budgets.writes[userID] + f.txs.writes[userID], f.err
}

func (f *fakeSnapshots) ReportData(ctx context.Context, userID int64, _, _ string) (ReportData, error) {
	f.txs.summaryCalls++
	budgets, err := f.budgets.list(userID)
	if err != nil {
		return ReportData{}, err
	}
	version, err := f.Version(ctx, userID)
	return ReportData{Version: version, Spent: f.txs.summary, Budgets: budgets}, err
}

func (f *fakeSnapshots) BudgetList(ctx context.Context, userID int64) (BudgetList, error) {
	budgets, err := f.budgets.list(userID)
	if err != nil {
		return BudgetList{}, err
	}
	version, err := f.Version(ctx, userID)
	return BudgetList{Version: version, Budgets: budgets}, err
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
