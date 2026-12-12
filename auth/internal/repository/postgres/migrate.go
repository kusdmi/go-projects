package postgres

import (
	"database/sql"
	"fmt"

	"github.com/pressly/goose/v3"

	"example.com/finance/auth/migrations"
)

// Свою таблицу версий берём, чтобы миграции auth и ledger не мешали друг другу в одной базе.
const migrationsTable = "auth_goose_db_version"

func Migrate(db *sql.DB) error {
	goose.SetBaseFS(migrations.FS)
	goose.SetTableName(migrationsTable)
	if err := goose.SetDialect("postgres"); err != nil {
		return fmt.Errorf("set goose dialect: %w", err)
	}
	if err := goose.Up(db, "."); err != nil {
		return fmt.Errorf("apply migrations: %w", err)
	}
	return nil
}
