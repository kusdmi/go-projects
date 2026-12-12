// Package ledger собирает сервис Ledger из слоёв. Пока Ledger не вынесен в отдельный
// gRPC-процесс, Gateway использует его напрямую через этот пакет.
package ledger

import (
	"context"
	"database/sql"
	"errors"

	"github.com/redis/go-redis/v9"

	"example.com/finance/ledger/internal/cache"
	"example.com/finance/ledger/internal/config"
	"example.com/finance/ledger/internal/repository/postgres"
	"example.com/finance/ledger/internal/usecase"
)

type Ledger struct {
	*usecase.Service
	db    *sql.DB
	redis *redis.Client
}

// New читает конфигурацию из окружения, подключается к PostgreSQL и Redis
// и применяет миграции.
func New(ctx context.Context) (*Ledger, error) {
	cfg, err := config.Load()
	if err != nil {
		return nil, err
	}

	db, err := postgres.Open(ctx, cfg.PostgresDSN)
	if err != nil {
		return nil, err
	}
	if err := postgres.Migrate(db); err != nil {
		db.Close()
		return nil, err
	}

	rdb, err := cache.Connect(ctx, cfg.RedisAddr, cfg.RedisPassword, cfg.RedisDB)
	if err != nil {
		db.Close()
		return nil, err
	}

	svc := usecase.New(
		postgres.NewBudgetRepository(db),
		postgres.NewTransactionRepository(db),
		cache.New(rdb),
		cfg.ReportCacheTTL,
	)
	return &Ledger{Service: svc, db: db, redis: rdb}, nil
}

func (l *Ledger) Close() error {
	return errors.Join(l.redis.Close(), l.db.Close())
}
