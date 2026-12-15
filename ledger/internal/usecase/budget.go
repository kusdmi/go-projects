package usecase

import (
	"context"
	"fmt"

	"example.com/finance/ledger/internal/domain"
)

// SetBudget создаёт или обновляет бюджет и возвращает его с нормализованной категорией.
// Сбрасывать кеш не нужно: репозиторий в той же транзакции увеличивает версию данных
// пользователя, и закешированные список бюджетов и отчёты перестают читаться.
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

// ListBudgets возвращает бюджеты пользователя. Список кешируется так же, как отчёт:
// под ключом с версией данных пользователя.
func (s *Service) ListBudgets(ctx context.Context, userID int64) ([]domain.Budget, error) {
	if userID <= 0 {
		return nil, domain.ErrUserRequired
	}

	cache := s.caches.Budgets
	if cache != nil {
		version, err := s.snapshots.Version(ctx, userID)
		if err != nil {
			return nil, fmt.Errorf("list budgets: %w", err)
		}
		var cached []domain.Budget
		if readCache(ctx, cache, budgetsKey(userID, version), &cached) {
			return cached, nil
		}
	}

	list, err := s.snapshots.BudgetList(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("list budgets: %w", err)
	}
	if cache != nil {
		writeCache(ctx, cache, budgetsKey(userID, list.Version), list.Budgets, s.caches.BudgetsTTL)
	}
	return list.Budgets, nil
}

func budgetsKey(userID, version int64) string {
	return fmt.Sprintf("budgets:all:%d:v%d", userID, version)
}
