package usecase

import (
	"context"
	"errors"
	"fmt"

	"example.com/finance/ledger/internal/domain"
)

// AddTransaction сохраняет транзакцию, если она не превышает бюджет категории.
// В tx записываются нормализованная категория и сгенерированные в БД ID и время создания.
func (s *Service) AddTransaction(ctx context.Context, tx *domain.Transaction) error {
	tx.Category = domain.NormalizeCategory(tx.Category)
	if err := tx.Validate(); err != nil {
		return err
	}

	budget, err := s.budgets.Get(ctx, tx.UserID, tx.Category)
	switch {
	case err == nil:
		spent, err := s.transactions.CategorySpent(ctx, tx.UserID, tx.Category)
		if err != nil {
			return fmt.Errorf("add transaction: %w", err)
		}
		if spent+tx.Amount > budget.Limit {
			return fmt.Errorf("%w for category %q: limit=%s, would be=%s",
				domain.ErrBudgetExceeded, budget.Category,
				domain.FormatAmount(budget.Limit), domain.FormatAmount(spent+tx.Amount))
		}
	case !errors.Is(err, domain.ErrBudgetNotFound):
		return fmt.Errorf("add transaction: check budget: %w", err)
	}

	if err := s.transactions.Add(ctx, tx); err != nil {
		return fmt.Errorf("add transaction: %w", err)
	}
	return nil
}

func (s *Service) ListTransactions(ctx context.Context, userID int64) ([]domain.Transaction, error) {
	if userID <= 0 {
		return nil, domain.ErrUserRequired
	}
	txs, err := s.transactions.List(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("list transactions: %w", err)
	}
	return txs, nil
}
