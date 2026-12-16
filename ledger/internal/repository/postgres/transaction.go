package postgres

import (
	"context"
	"database/sql"
	"errors"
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

// Add сохраняет транзакцию и записывает в tx сгенерированные в БД ID и время создания.
// Если у категории есть бюджет, его строка блокируется (SELECT ... FOR UPDATE) до конца
// транзакции БД, и перед вставкой вызывается check с бюджетом и тратами за календарный месяц
// даты транзакции. Параллельный запрос по той же категории ждёт блокировку и считает траты
// уже с учётом этой записи, поэтому вместе они лимит не превысят. В той же транзакции БД
// увеличивается версия данных пользователя.
func (r *TransactionRepository) Add(ctx context.Context, tx *domain.Transaction, check func(b domain.Budget, monthSpent int64) error) error {
	dbTx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin: %w", err)
	}
	defer dbTx.Rollback()

	budget, found, err := lockBudget(ctx, dbTx, tx.UserID, tx.Category)
	if err != nil {
		return err
	}
	if found {
		spent, err := monthSpent(ctx, dbTx, tx.UserID, tx.Category, tx.Date)
		if err != nil {
			return err
		}
		if err := check(budget, spent); err != nil {
			return err
		}
	}

	if err := insertTransaction(ctx, dbTx, tx.UserID, tx); err != nil {
		return err
	}
	if err := bumpVersion(ctx, dbTx, tx.UserID); err != nil {
		return err
	}

	if err := dbTx.Commit(); err != nil {
		return fmt.Errorf("commit: %w", err)
	}
	return nil
}

// AddBatch сохраняет транзакции пользователя userID в одной транзакции БД. Для транзакций
// с бюджетом категории, как в Add, вызывается check с тратами за месяц, в которые входят
// и уже сохранённые транзакции этого же вызова. Транзакции, для которых check вернул ошибку,
// пропускаются, а ошибка возвращается в rejected под тем же индексом. Версия данных растёт
// один раз в конце, если сохранена хотя бы одна транзакция. При ошибке БД не сохраняется ничего.
func (r *TransactionRepository) AddBatch(ctx context.Context, userID int64, txs []domain.Transaction, check func(tx domain.Transaction, b domain.Budget, monthSpent int64) error) ([]error, error) {
	dbTx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin: %w", err)
	}
	defer dbTx.Rollback()

	budgets, err := lockBudgets(ctx, dbTx, userID, txs)
	if err != nil {
		return nil, err
	}

	rejected := make([]error, len(txs))
	saved := 0
	for i := range txs {
		tx := &txs[i]
		if b, ok := budgets[tx.Category]; ok {
			spent, err := monthSpent(ctx, dbTx, userID, tx.Category, tx.Date)
			if err != nil {
				return nil, err
			}
			if err := check(*tx, b, spent); err != nil {
				rejected[i] = err
				continue
			}
		}
		if err := insertTransaction(ctx, dbTx, userID, tx); err != nil {
			return nil, err
		}
		saved++
	}

	if saved > 0 {
		if err := bumpVersion(ctx, dbTx, userID); err != nil {
			return nil, err
		}
	}
	if err := dbTx.Commit(); err != nil {
		return nil, fmt.Errorf("commit: %w", err)
	}
	return rejected, nil
}

func insertTransaction(ctx context.Context, dbTx *sql.Tx, userID int64, tx *domain.Transaction) error {
	query := `
		INSERT INTO expenses (user_id, amount, category, description, date)
		VALUES ($1, $2::numeric / 100, $3, $4, $5)
		RETURNING id, created_at
	`
	err := dbTx.QueryRowContext(ctx, query, userID, tx.Amount, tx.Category, tx.Description, tx.Date).
		Scan(&tx.ID, &tx.CreatedAt)
	if err != nil {
		return fmt.Errorf("insert transaction: %w", err)
	}
	tx.UserID = userID
	return nil
}

// lockBudgets блокирует бюджеты всех категорий из txs одним запросом в порядке категорий.
// Порядок одинаковый у всех вызовов, поэтому два параллельных импорта не ждут друг друга по кругу
// (Add блокирует одну строку бюджета и тоже не может замкнуть цикл).
func lockBudgets(ctx context.Context, dbTx *sql.Tx, userID int64, txs []domain.Transaction) (map[string]domain.Budget, error) {
	categories := make([]string, 0, len(txs))
	seen := make(map[string]bool)
	for _, tx := range txs {
		if !seen[tx.Category] {
			seen[tx.Category] = true
			categories = append(categories, tx.Category)
		}
	}

	query := `
		SELECT category, (limit_amount * 100)::bigint
		FROM budgets
		WHERE user_id = $1 AND category = ANY($2)
		ORDER BY category
		FOR UPDATE
	`
	rows, err := dbTx.QueryContext(ctx, query, userID, categories)
	if err != nil {
		return nil, fmt.Errorf("lock budgets: %w", err)
	}
	defer rows.Close()

	budgets := make(map[string]domain.Budget)
	for rows.Next() {
		b := domain.Budget{UserID: userID}
		if err := rows.Scan(&b.Category, &b.Limit); err != nil {
			return nil, fmt.Errorf("scan budget: %w", err)
		}
		budgets[b.Category] = b
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("lock budgets: %w", err)
	}
	return budgets, nil
}

func lockBudget(ctx context.Context, dbTx *sql.Tx, userID int64, category string) (domain.Budget, bool, error) {
	b := domain.Budget{UserID: userID}
	query := `
		SELECT category, (limit_amount * 100)::bigint
		FROM budgets
		WHERE user_id = $1 AND category = $2
		FOR UPDATE
	`
	err := dbTx.QueryRowContext(ctx, query, userID, category).Scan(&b.Category, &b.Limit)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Budget{}, false, nil
	}
	if err != nil {
		return domain.Budget{}, false, fmt.Errorf("lock budget: %w", err)
	}
	return b, true, nil
}

// monthSpent возвращает траты пользователя по категории за календарный месяц даты date в копейках.
func monthSpent(ctx context.Context, dbTx *sql.Tx, userID int64, category, date string) (int64, error) {
	var spent int64
	query := `
		SELECT COALESCE((SUM(amount) * 100)::bigint, 0)
		FROM expenses
		WHERE user_id = $1 AND category = $2
		  AND date >= date_trunc('month', $3::date)
		  AND date < date_trunc('month', $3::date) + interval '1 month'
	`
	if err := dbTx.QueryRowContext(ctx, query, userID, category, date).Scan(&spent); err != nil {
		return 0, fmt.Errorf("sum month spending: %w", err)
	}
	return spent, nil
}

// List возвращает транзакции пользователя, новые сверху. Пустые поля фильтра не ограничивают выборку.
func (r *TransactionRepository) List(ctx context.Context, userID int64, f domain.TransactionFilter) ([]domain.Transaction, error) {
	query := `
		SELECT id, (amount * 100)::bigint, category, description, date, created_at
		FROM expenses
		WHERE user_id = $1
		  AND ($2::date IS NULL OR date >= $2::date)
		  AND ($3::date IS NULL OR date <= $3::date)
		  AND ($4::text IS NULL OR category = $4::text)
		ORDER BY date DESC, id DESC
	`
	rows, err := r.db.QueryContext(ctx, query, userID, nullIfEmpty(f.From), nullIfEmpty(f.To), nullIfEmpty(f.Category))
	if err != nil {
		return nil, fmt.Errorf("select transactions: %w", err)
	}
	return scanTransactions(rows, userID)
}

// ListByPeriod возвращает транзакции пользователя за период [from, to] в порядке дат.
func (r *TransactionRepository) ListByPeriod(ctx context.Context, userID int64, from, to string) ([]domain.Transaction, error) {
	query := `
		SELECT id, (amount * 100)::bigint, category, description, date, created_at
		FROM expenses
		WHERE user_id = $1 AND date BETWEEN $2 AND $3
		ORDER BY date, id
	`
	rows, err := r.db.QueryContext(ctx, query, userID, from, to)
	if err != nil {
		return nil, fmt.Errorf("select transactions by period: %w", err)
	}
	return scanTransactions(rows, userID)
}

func nullIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func scanTransactions(rows *sql.Rows, userID int64) ([]domain.Transaction, error) {
	defer rows.Close()

	var txs []domain.Transaction
	for rows.Next() {
		tx := domain.Transaction{UserID: userID}
		var desc sql.NullString
		var date time.Time
		if err := rows.Scan(&tx.ID, &tx.Amount, &tx.Category, &desc, &date, &tx.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan transaction: %w", err)
		}
		tx.Description = desc.String
		tx.Date = date.Format(time.DateOnly)
		txs = append(txs, tx)
	}
	return txs, rows.Err()
}

// summaryByCategory возвращает траты пользователя по категориям за период [from, to] в копейках.
func summaryByCategory(ctx context.Context, q querier, userID int64, from, to string) (map[string]int64, error) {
	query := `
		SELECT category, (SUM(amount) * 100)::bigint
		FROM expenses
		WHERE user_id = $1 AND date BETWEEN $2 AND $3
		GROUP BY category
	`
	rows, err := q.QueryContext(ctx, query, userID, from, to)
	if err != nil {
		return nil, fmt.Errorf("select summary: %w", err)
	}
	defer rows.Close()

	summary := make(map[string]int64)
	for rows.Next() {
		var category string
		var total int64
		if err := rows.Scan(&category, &total); err != nil {
			return nil, fmt.Errorf("scan summary: %w", err)
		}
		summary[category] = total
	}
	return summary, rows.Err()
}
