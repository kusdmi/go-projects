package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"example.com/finance/ledger/internal/domain"
)

type BudgetRepository struct {
	db *sql.DB
}

func NewBudgetRepository(db *sql.DB) *BudgetRepository {
	return &BudgetRepository{db: db}
}

// Set создаёт бюджет категории пользователя или обновляет лимит существующего
// и в той же транзакции БД увеличивает версию данных пользователя.
func (r *BudgetRepository) Set(ctx context.Context, b domain.Budget) error {
	dbTx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin: %w", err)
	}
	defer dbTx.Rollback()

	query := `
		INSERT INTO budgets (user_id, category, limit_amount)
		VALUES ($1, $2, $3::numeric / 100)
		ON CONFLICT (user_id, category) DO UPDATE
		SET limit_amount = EXCLUDED.limit_amount
	`
	if _, err := dbTx.ExecContext(ctx, query, b.UserID, b.Category, b.Limit); err != nil {
		return fmt.Errorf("upsert budget: %w", err)
	}
	if err := bumpVersion(ctx, dbTx, b.UserID); err != nil {
		return err
	}

	if err := dbTx.Commit(); err != nil {
		return fmt.Errorf("commit: %w", err)
	}
	return nil
}

func (r *BudgetRepository) Get(ctx context.Context, userID int64, category string) (domain.Budget, error) {
	b := domain.Budget{UserID: userID}
	query := `
		SELECT category, (limit_amount * 100)::bigint
		FROM budgets
		WHERE user_id = $1 AND category = $2
	`
	err := r.db.QueryRowContext(ctx, query, userID, category).Scan(&b.Category, &b.Limit)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Budget{}, domain.ErrBudgetNotFound
	}
	if err != nil {
		return domain.Budget{}, fmt.Errorf("select budget: %w", err)
	}
	return b, nil
}

func (r *BudgetRepository) List(ctx context.Context, userID int64) ([]domain.Budget, error) {
	return listBudgets(ctx, r.db, userID)
}

func listBudgets(ctx context.Context, q querier, userID int64) ([]domain.Budget, error) {
	query := `
		SELECT category, (limit_amount * 100)::bigint
		FROM budgets
		WHERE user_id = $1
		ORDER BY category
	`
	rows, err := q.QueryContext(ctx, query, userID)
	if err != nil {
		return nil, fmt.Errorf("select budgets: %w", err)
	}
	defer rows.Close()

	var budgets []domain.Budget
	for rows.Next() {
		b := domain.Budget{UserID: userID}
		if err := rows.Scan(&b.Category, &b.Limit); err != nil {
			return nil, fmt.Errorf("scan budget: %w", err)
		}
		budgets = append(budgets, b)
	}
	return budgets, rows.Err()
}
