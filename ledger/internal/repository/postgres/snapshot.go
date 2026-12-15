package postgres

import (
	"context"
	"database/sql"
	"fmt"

	"example.com/finance/ledger/internal/usecase"
)

// SnapshotRepository читает данные пользователя вместе с их версией одним снимком БД.
// Тогда версия в ключе кеша точно соответствует закешированному значению.
type SnapshotRepository struct {
	db *sql.DB
}

func NewSnapshotRepository(db *sql.DB) *SnapshotRepository {
	return &SnapshotRepository{db: db}
}

func (r *SnapshotRepository) Version(ctx context.Context, userID int64) (int64, error) {
	return version(ctx, r.db, userID)
}

func (r *SnapshotRepository) ReportData(ctx context.Context, userID int64, from, to string) (usecase.ReportData, error) {
	var data usecase.ReportData
	err := r.inSnapshot(ctx, func(dbTx *sql.Tx) error {
		var err error
		if data.Version, err = version(ctx, dbTx, userID); err != nil {
			return err
		}
		if data.Spent, err = summaryByCategory(ctx, dbTx, userID, from, to); err != nil {
			return err
		}
		data.Budgets, err = listBudgets(ctx, dbTx, userID)
		return err
	})
	return data, err
}

func (r *SnapshotRepository) BudgetList(ctx context.Context, userID int64) (usecase.BudgetList, error) {
	var list usecase.BudgetList
	err := r.inSnapshot(ctx, func(dbTx *sql.Tx) error {
		var err error
		if list.Version, err = version(ctx, dbTx, userID); err != nil {
			return err
		}
		list.Budgets, err = listBudgets(ctx, dbTx, userID)
		return err
	})
	return list, err
}

// inSnapshot выполняет fn в read-only транзакции REPEATABLE READ: все запросы внутри видят
// один и тот же снимок, даже если параллельно коммитятся новые траты или бюджеты.
func (r *SnapshotRepository) inSnapshot(ctx context.Context, fn func(*sql.Tx) error) error {
	dbTx, err := r.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return fmt.Errorf("begin snapshot: %w", err)
	}
	defer dbTx.Rollback()

	if err := fn(dbTx); err != nil {
		return err
	}
	if err := dbTx.Commit(); err != nil {
		return fmt.Errorf("commit snapshot: %w", err)
	}
	return nil
}
