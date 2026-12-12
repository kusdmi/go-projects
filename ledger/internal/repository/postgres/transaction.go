package postgres

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"example.com/finance/ledger/internal/domain"
)

type TransactionRepository struct {
	db *sql.DB
}

func NewTransactionRepository(db *sql.DB) *TransactionRepository {
	return &TransactionRepository{db: db}
}

// Add сохраняет транзакцию и записывает в tx сгенерированный в БД ID.
func (r *TransactionRepository) Add(ctx context.Context, tx *domain.Transaction) error {
	query := `
		INSERT INTO expenses (amount, category, description, date)
		VALUES ($1, $2, $3, $4)
		RETURNING id
	`
	err := r.db.QueryRowContext(ctx, query, tx.Amount, tx.Category, tx.Description, tx.Date).Scan(&tx.ID)
	if err != nil {
		return fmt.Errorf("insert transaction: %w", err)
	}
	return nil
}

func (r *TransactionRepository) List(ctx context.Context) ([]domain.Transaction, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT id, amount, category, description, date FROM expenses ORDER BY date DESC, id DESC`)
	if err != nil {
		return nil, fmt.Errorf("select transactions: %w", err)
	}
	defer rows.Close()

	var txs []domain.Transaction
	for rows.Next() {
		var tx domain.Transaction
		var desc sql.NullString
		var date time.Time
		if err := rows.Scan(&tx.ID, &tx.Amount, &tx.Category, &desc, &date); err != nil {
			return nil, fmt.Errorf("scan transaction: %w", err)
		}
		tx.Description = desc.String
		tx.Date = date.Format(time.DateOnly)
		txs = append(txs, tx)
	}
	return txs, rows.Err()
}

func (r *TransactionRepository) CategorySpent(ctx context.Context, category string) (float64, error) {
	var spent float64
	query := `SELECT COALESCE(SUM(amount), 0) FROM expenses WHERE category = $1`
	if err := r.db.QueryRowContext(ctx, query, category).Scan(&spent); err != nil {
		return 0, fmt.Errorf("sum category spending: %w", err)
	}
	return spent, nil
}

// SummaryByCategory возвращает суммы расходов по категориям за период [from, to].
func (r *TransactionRepository) SummaryByCategory(ctx context.Context, from, to string) (map[string]float64, error) {
	query := `
		SELECT category, SUM(amount)
		FROM expenses
		WHERE date BETWEEN $1 AND $2
		GROUP BY category
	`
	rows, err := r.db.QueryContext(ctx, query, from, to)
	if err != nil {
		return nil, fmt.Errorf("select summary: %w", err)
	}
	defer rows.Close()

	summary := make(map[string]float64)
	for rows.Next() {
		var category string
		var total float64
		if err := rows.Scan(&category, &total); err != nil {
			return nil, fmt.Errorf("scan summary: %w", err)
		}
		summary[category] = total
	}
	return summary, rows.Err()
}
