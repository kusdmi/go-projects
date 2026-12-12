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
	Add(ctx context.Context, tx *domain.Transaction) error
	List(ctx context.Context, userID int64) ([]domain.Transaction, error)
	CategorySpent(ctx context.Context, userID int64, category string) (int64, error)
	SummaryByCategory(ctx context.Context, userID int64, from, to string) (map[string]int64, error)
}

type ReportCache interface {
	Get(ctx context.Context, key string) ([]byte, bool, error)
	Set(ctx context.Context, key string, value []byte, ttl time.Duration) error
}

type Service struct {
	budgets      BudgetRepository
	transactions TransactionRepository
	reportCache  ReportCache
	reportTTL    time.Duration
}

func New(budgets BudgetRepository, transactions TransactionRepository, reportCache ReportCache, reportTTL time.Duration) *Service {
	return &Service{
		budgets:      budgets,
		transactions: transactions,
		reportCache:  reportCache,
		reportTTL:    reportTTL,
	}
}
