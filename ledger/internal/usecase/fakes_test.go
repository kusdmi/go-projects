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
	failAt       int
	batchCalls   int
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
	if b, ok := f.budget(tx.UserID, tx.Category); ok {
		if err := check(b, monthSpentIn(f.items, *tx)); err != nil {
			return err
		}
	}
	tx.ID = int64(len(f.items) + 1)
	f.items = append(f.items, *tx)
	f.writes = bump(f.writes, tx.UserID)
	return nil
}

// AddBatch повторяет контракт репозитория: всё или ничего, версия растёт один раз.
// failAt > 0 — номер транзакции (с 1), на которой «падает БД», как addErr, но в середине.
func (f *fakeTransactions) AddBatch(_ context.Context, userID int64, txs []domain.Transaction, check func(domain.Transaction, domain.Budget, int64) error) ([]error, error) {
	f.batchCalls++
	if f.addErr != nil && f.failAt == 0 {
		return nil, f.addErr
	}
	items := append([]domain.Transaction(nil), f.items...)
	rejected := make([]error, len(txs))
	saved := 0
	for i, tx := range txs {
		if f.failAt == i+1 {
			return nil, f.addErr
		}
		if b, ok := f.budget(userID, tx.Category); ok {
			if err := check(tx, b, monthSpentIn(items, tx)); err != nil {
				rejected[i] = err
				continue
			}
		}
		tx.ID = int64(len(items) + 1)
		items = append(items, tx)
		saved++
	}
	f.items = items
	if saved > 0 {
		f.writes = bump(f.writes, userID)
	}
	return rejected, nil
}

func (f *fakeTransactions) budget(userID int64, category string) (domain.Budget, bool) {
	for _, b := range f.budgets {
		if b.UserID == userID && b.Category == category {
			return b, true
		}
	}
	return domain.Budget{}, false
}

func monthSpentIn(items []domain.Transaction, tx domain.Transaction) int64 {
	var spent int64
	for _, old := range items {
		if old.UserID == tx.UserID && old.Category == tx.Category && old.Date[:7] == tx.Date[:7] {
			spent += old.Amount
		}
	}
	return spent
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
// versionErr — ошибка только отдельного чтения версии, снимки при этом читаются.
type fakeSnapshots struct {
	budgets    *fakeBudgets
	txs        *fakeTransactions
	versionErr error
}

func (f *fakeSnapshots) Version(_ context.Context, userID int64) (int64, error) {
	if f.versionErr != nil {
		return 0, f.versionErr
	}
	return f.version(userID), nil
}

func (f *fakeSnapshots) version(userID int64) int64 {
	return f.budgets.writes[userID] + f.txs.writes[userID]
}

func (f *fakeSnapshots) ReportData(_ context.Context, userID int64, _, _ string) (ReportData, error) {
	f.txs.summaryCalls++
	budgets, err := f.budgets.list(userID)
	if err != nil {
		return ReportData{}, err
	}
	return ReportData{Version: f.version(userID), Spent: f.txs.summary, Budgets: budgets}, nil
}

func (f *fakeSnapshots) BudgetList(_ context.Context, userID int64) (BudgetList, error) {
	budgets, err := f.budgets.list(userID)
	if err != nil {
		return BudgetList{}, err
	}
	return BudgetList{Version: f.version(userID), Budgets: budgets}, nil
}

type fakeCache struct {
	data          map[string][]byte
	ttl           time.Duration
	getErr        error
	versionFailed int
	setCtxErr     error
}

func (f *fakeCache) VersionFailed() { f.versionFailed++ }

func (f *fakeCache) Get(_ context.Context, key string) ([]byte, bool, error) {
	if f.getErr != nil {
		return nil, false, f.getErr
	}
	v, ok := f.data[key]
	return v, ok, nil
}

func (f *fakeCache) Set(ctx context.Context, key string, value []byte, ttl time.Duration) error {
	f.setCtxErr = ctx.Err()
	if f.data == nil {
		f.data = make(map[string][]byte)
	}
	f.data[key] = value
	f.ttl = ttl
	return nil
}
