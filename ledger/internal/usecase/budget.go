package usecase

import (
	"context"
	"fmt"

	"example.com/finance/ledger/internal/domain"
)

func (s *Service) SetBudget(ctx context.Context, b domain.Budget) error {
	if err := b.Validate(); err != nil {
		return err
	}
	if err := s.budgets.Set(ctx, b); err != nil {
		return fmt.Errorf("set budget: %w", err)
	}
	return nil
}

func (s *Service) GetBudget(ctx context.Context, userID int64, category string) (domain.Budget, error) {
	return s.budgets.Get(ctx, userID, category)
}

func (s *Service) ListBudgets(ctx context.Context, userID int64) ([]domain.Budget, error) {
	budgets, err := s.budgets.List(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("list budgets: %w", err)
	}
	return budgets, nil
}
