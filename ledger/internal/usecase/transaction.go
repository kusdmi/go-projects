package usecase

import (
	"context"
	"errors"
	"fmt"

	"example.com/finance/ledger/internal/domain"
)

// AddTransaction сохраняет транзакцию, если она не превышает бюджет категории.
// Сгенерированный в БД ID записывается в tx.
func (s *Service) AddTransaction(ctx context.Context, tx *domain.Transaction) error {
	if err := tx.Validate(); err != nil {
		return err
	}

	budget, err := s.budgets.Get(ctx, tx.Category)
	switch {
	case err == nil:
		spent, err := s.transactions.CategorySpent(ctx, tx.Category)
		if err != nil {
			return fmt.Errorf("add transaction: %w", err)
		}
		if spent+tx.Amount > budget.Limit {
			return fmt.Errorf("%w for category %q: limit=%.2f, would be=%.2f",
				domain.ErrBudgetExceeded, budget.Category, budget.Limit, spent+tx.Amount)
		}
	case !errors.Is(err, domain.ErrBudgetNotFound):
		return fmt.Errorf("add transaction: check budget: %w", err)
	}

	if err := s.transactions.Add(ctx, tx); err != nil {
		return fmt.Errorf("add transaction: %w", err)
	}
	return nil
}

func (s *Service) ListTransactions(ctx context.Context) ([]domain.Transaction, error) {
	txs, err := s.transactions.List(ctx)
	if err != nil {
		return nil, fmt.Errorf("list transactions: %w", err)
	}
	return txs, nil
}
