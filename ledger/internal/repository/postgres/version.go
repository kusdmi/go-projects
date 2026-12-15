package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

// querier — общее у *sql.DB и *sql.Tx, чтобы одни и те же запросы шли и без транзакции, и внутри неё.
type querier interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// bumpVersion увеличивает версию данных пользователя. Вызывается в транзакции записи после изменения
// данных: строка версии блокируется до COMMIT, поэтому записи одного пользователя упорядочены.
func bumpVersion(ctx context.Context, dbTx *sql.Tx, userID int64) error {
	query := `
		INSERT INTO cache_versions (user_id, version)
		VALUES ($1, 1)
		ON CONFLICT (user_id) DO UPDATE
		SET version = cache_versions.version + 1
	`
	if _, err := dbTx.ExecContext(ctx, query, userID); err != nil {
		return fmt.Errorf("bump version: %w", err)
	}
	return nil
}

// version возвращает версию данных пользователя или 0, если он ещё ничего не записывал.
func version(ctx context.Context, q querier, userID int64) (int64, error) {
	var v int64
	err := q.QueryRowContext(ctx, `SELECT version FROM cache_versions WHERE user_id = $1`, userID).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("select version: %w", err)
	}
	return v, nil
}
