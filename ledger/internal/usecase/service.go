package usecase

import (
	"context"

	"example.com/finance/ledger/internal/domain"
)

type BudgetRepository interface {
	Set(ctx context.Context, b domain.Budget) error
	Get(ctx context.Context, userID int64, category string) (domain.Budget, error)
}

type TransactionRepository interface {
	// Add сохраняет транзакцию. Если у категории есть бюджет, Add атомарно (без гонок
	// с параллельными вызовами) считает траты за месяц даты транзакции, вызывает check
	// и не сохраняет транзакцию, если check вернул ошибку.
	Add(ctx context.Context, tx *domain.Transaction, check func(b domain.Budget, monthSpent int64) error) error
	// AddBatch сохраняет транзакции одного пользователя в одной транзакции БД с той же проверкой
	// бюджета, что и Add; траты месяца включают уже сохранённые транзакции этого вызова.
	// Транзакции, для которых check вернул ошибку, не сохраняются, ошибка возвращается в rejected
	// под тем же индексом. Версия данных растёт один раз, если сохранена хотя бы одна транзакция.
	// При ошибке БД не сохраняется ничего.
	AddBatch(ctx context.Context, userID int64, txs []domain.Transaction, check func(tx domain.Transaction, b domain.Budget, monthSpent int64) error) (rejected []error, err error)
	List(ctx context.Context, userID int64, f domain.TransactionFilter) ([]domain.Transaction, error)
	ListByPeriod(ctx context.Context, userID int64, from, to string) ([]domain.Transaction, error)
}

// ReportData — траты по категориям и бюджеты пользователя, прочитанные одним снимком БД,
// и версия этих данных.
type ReportData struct {
	Version int64
	Spent   map[string]int64
	Budgets []domain.Budget
}

// BudgetList — бюджеты пользователя и версия данных, с которой они прочитаны.
type BudgetList struct {
	Version int64
	Budgets []domain.Budget
}

// SnapshotRepository читает данные для кешируемых ответов. Версия данных пользователя растёт
// в той же транзакции БД, что и любая запись трат или бюджета, и входит в ключи кеша.
type SnapshotRepository interface {
	// Version возвращает текущую версию данных пользователя, 0 — если он ещё ничего не записывал.
	Version(ctx context.Context, userID int64) (int64, error)
	ReportData(ctx context.Context, userID int64, from, to string) (ReportData, error)
	BudgetList(ctx context.Context, userID int64) (BudgetList, error)
}

type Service struct {
	budgets      BudgetRepository
	transactions TransactionRepository
	snapshots    SnapshotRepository
	caches       Caches
}

func New(budgets BudgetRepository, transactions TransactionRepository, snapshots SnapshotRepository, caches Caches) *Service {
	return &Service{
		budgets:      budgets,
		transactions: transactions,
		snapshots:    snapshots,
		caches:       caches,
	}
}
