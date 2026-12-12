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

func (s *Service) GetBudget(ctx context.Context, category string) (domain.Budget, error) {
	return s.budgets.Get(ctx, category)
}

func (s *Service) ListBudgets(ctx context.Context) ([]domain.Budget, error) {
	budgets, err := s.budgets.List(ctx)
	if err != nil {
		return nil, fmt.Errorf("list budgets: %w", err)
	}
	return budgets, nil
}
