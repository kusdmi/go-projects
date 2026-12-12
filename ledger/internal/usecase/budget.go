package usecase

import (
	"context"
	"fmt"

	"example.com/finance/ledger/internal/domain"
)

// SetBudget создаёт или обновляет бюджет и возвращает его с нормализованной категорией.
func (s *Service) SetBudget(ctx context.Context, b domain.Budget) (domain.Budget, error) {
	b.Category = domain.NormalizeCategory(b.Category)
	if err := b.Validate(); err != nil {
		return domain.Budget{}, err
	}
	if err := s.budgets.Set(ctx, b); err != nil {
		return domain.Budget{}, fmt.Errorf("set budget: %w", err)
	}
	return b, nil
}

func (s *Service) GetBudget(ctx context.Context, userID int64, category string) (domain.Budget, error) {
	return s.budgets.Get(ctx, userID, domain.NormalizeCategory(category))
}

func (s *Service) ListBudgets(ctx context.Context, userID int64) ([]domain.Budget, error) {
	if userID <= 0 {
		return nil, domain.ErrUserRequired
	}
	budgets, err := s.budgets.List(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("list budgets: %w", err)
	}
	return budgets, nil
}
