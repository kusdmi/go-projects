package usecase

import (
	"context"
	"errors"
	"fmt"

	"example.com/finance/ledger/internal/domain"
)

// AddTransaction сохраняет транзакцию, если вместе с ней траты за календарный месяц
// не превысят бюджет категории. Если бюджета нет, транзакция сохраняется без проверки.
// В tx записываются нормализованная категория и сгенерированные в БД ID и время создания.
func (s *Service) AddTransaction(ctx context.Context, tx *domain.Transaction) error {
	if err := s.saveTransaction(ctx, tx); err != nil {
		return err
	}
	s.invalidateReports(ctx, tx.UserID)
	return nil
}

// saveTransaction — AddTransaction без сброса кеша отчётов: импорт сбрасывает его один раз на весь файл.
func (s *Service) saveTransaction(ctx context.Context, tx *domain.Transaction) error {
	tx.Category = domain.NormalizeCategory(tx.Category)
	if err := tx.Validate(); err != nil {
		return err
	}

	check := func(b domain.Budget, monthSpent int64) error {
		return b.CheckSpending(monthSpent, tx.Amount)
	}
	if err := s.transactions.Add(ctx, tx, check); err != nil {
		if errors.Is(err, domain.ErrBudgetExceeded) {
			return err
		}
		return fmt.Errorf("add transaction: %w", err)
	}
	return nil
}

// ListTransactions возвращает транзакции пользователя, новые сверху. Все поля фильтра необязательны,
// категория нормализуется так же, как при создании транзакции.
func (s *Service) ListTransactions(ctx context.Context, userID int64, f domain.TransactionFilter) ([]domain.Transaction, error) {
	if userID <= 0 {
		return nil, domain.ErrUserRequired
	}
	f.Category = domain.NormalizeCategory(f.Category)
	if err := f.Validate(); err != nil {
		return nil, err
	}
	txs, err := s.transactions.List(ctx, userID, f)
	if err != nil {
		return nil, fmt.Errorf("list transactions: %w", err)
	}
	return txs, nil
}
