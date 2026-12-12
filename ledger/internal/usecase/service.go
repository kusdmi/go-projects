package usecase

import (
	"context"
	"time"

	"example.com/finance/ledger/internal/domain"
)

type BudgetRepository interface {
	Set(ctx context.Context, b domain.Budget) error
	Get(ctx context.Context, userID int64, category string) (domain.Budget, error)
	List(ctx context.Context, userID int64) ([]domain.Budget, error)
}

type TransactionRepository interface {
	// Add сохраняет транзакцию. Если у категории есть бюджет, Add атомарно (без гонок
	// с параллельными вызовами) считает траты за месяц даты транзакции, вызывает check
	// и не сохраняет транзакцию, если check вернул ошибку.
	Add(ctx context.Context, tx *domain.Transaction, check func(b domain.Budget, monthSpent int64) error) error
	List(ctx context.Context, userID int64, f domain.TransactionFilter) ([]domain.Transaction, error)
	ListByPeriod(ctx context.Context, userID int64, from, to string) ([]domain.Transaction, error)
	SummaryByCategory(ctx context.Context, userID int64, from, to string) (map[string]int64, error)
}

type ReportCache interface {
	Get(ctx context.Context, key string) ([]byte, bool, error)
	Set(ctx context.Context, key string, value []byte, ttl time.Duration) error
}

// Caches — кеши сервиса. Нулевое значение (или nil в поле кеша) — работа без кеша,
// например когда Redis недоступен при старте.
type Caches struct {
	Reports   ReportCache
	ReportTTL time.Duration
}

type Service struct {
	budgets      BudgetRepository
	transactions TransactionRepository
	caches       Caches
}

func New(budgets BudgetRepository, transactions TransactionRepository, caches Caches) *Service {
	return &Service{
		budgets:      budgets,
		transactions: transactions,
		caches:       caches,
	}
}
