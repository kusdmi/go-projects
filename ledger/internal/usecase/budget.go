package usecase

import (
	"context"
	"fmt"
	"log/slog"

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
	s.invalidateBudgets(ctx, b.UserID)
	s.invalidateReports(ctx, b.UserID)
	return b, nil
}

func (s *Service) GetBudget(ctx context.Context, userID int64, category string) (domain.Budget, error) {
	return s.budgets.Get(ctx, userID, domain.NormalizeCategory(category))
}

func (s *Service) ListBudgets(ctx context.Context, userID int64) ([]domain.Budget, error) {
	if userID <= 0 {
		return nil, domain.ErrUserRequired
	}

	key := budgetsKey(userID)
	var cached []domain.Budget
	if readCache(ctx, s.caches.Budgets, key, &cached) {
		return cached, nil
	}

	budgets, err := s.budgets.List(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("list budgets: %w", err)
	}
	writeCache(ctx, s.caches.Budgets, key, budgets, s.caches.BudgetsTTL)
	return budgets, nil
}

func budgetsKey(userID int64) string {
	return fmt.Sprintf("budgets:all:%d", userID)
}

// invalidateBudgets удаляет кешированный список бюджетов пользователя. Ошибка Redis только логируется:
// бюджет уже сохранён, а устаревший список сам истечёт по TTL.
func (s *Service) invalidateBudgets(ctx context.Context, userID int64) {
	if s.caches.Budgets == nil {
		return
	}
	key := budgetsKey(userID)
	if err := s.caches.Budgets.Delete(ctx, key); err != nil {
		slog.Warn("cache invalidation failed", "key", key, "err", err)
		return
	}
	slog.Info("cache invalidated", "key", key)
}
