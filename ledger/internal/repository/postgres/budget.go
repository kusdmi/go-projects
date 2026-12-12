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

// Set создаёт бюджет категории или обновляет лимит существующего.
func (r *BudgetRepository) Set(ctx context.Context, b domain.Budget) error {
	query := `
		INSERT INTO budgets (category, limit_amount)
		VALUES ($1, $2::numeric / 100)
		ON CONFLICT (category) DO UPDATE
		SET limit_amount = EXCLUDED.limit_amount
	`
	if _, err := r.db.ExecContext(ctx, query, b.Category, b.Limit); err != nil {
		return fmt.Errorf("upsert budget: %w", err)
	}
	return nil
}

func (r *BudgetRepository) Get(ctx context.Context, category string) (domain.Budget, error) {
	var b domain.Budget
	query := `SELECT category, (limit_amount * 100)::bigint FROM budgets WHERE category = $1`
	err := r.db.QueryRowContext(ctx, query, category).Scan(&b.Category, &b.Limit)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Budget{}, domain.ErrBudgetNotFound
	}
	if err != nil {
		return domain.Budget{}, fmt.Errorf("select budget: %w", err)
	}
	return b, nil
}

func (r *BudgetRepository) List(ctx context.Context) ([]domain.Budget, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT category, (limit_amount * 100)::bigint FROM budgets ORDER BY category`)
	if err != nil {
		return nil, fmt.Errorf("select budgets: %w", err)
	}
	defer rows.Close()

	var budgets []domain.Budget
	for rows.Next() {
		var b domain.Budget
		if err := rows.Scan(&b.Category, &b.Limit); err != nil {
			return nil, fmt.Errorf("scan budget: %w", err)
		}
		budgets = append(budgets, b)
	}
	return budgets, rows.Err()
}
