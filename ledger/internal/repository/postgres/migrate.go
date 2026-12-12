package postgres

import (
	"database/sql"
	"fmt"

	"github.com/pressly/goose/v3"

	"example.com/finance/ledger/migrations"
)

// Свою таблицу версий берём, чтобы миграции ledger и auth не мешали друг другу в одной базе.
const migrationsTable = "ledger_goose_db_version"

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
