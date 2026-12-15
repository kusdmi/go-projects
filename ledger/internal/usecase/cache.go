package usecase

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"time"
)

// Cache — хранилище закешированных ответов. Удалять ключи не нужно: в каждый ключ входит
// версия данных пользователя, после записи ключи старой версии больше не читаются
// и истекают по TTL.
type Cache interface {
	Get(ctx context.Context, key string) ([]byte, bool, error)
	Set(ctx context.Context, key string, value []byte, ttl time.Duration) error
}

// Caches — кеши сервиса. Нулевое значение (или nil в поле кеша) — работа без кеша.
type Caches struct {
	Reports    Cache
	ReportTTL  time.Duration
	Budgets    Cache
	BudgetsTTL time.Duration
}

// readCache читает JSON из кеша в v. Ошибки кеша только логируются: при false значение берётся из БД.
func readCache(ctx context.Context, c Cache, key string, v any) bool {
	data, ok, err := c.Get(ctx, key)
	if err != nil {
		slog.Warn("cache get failed", "key", key, "err", err)
		return false
	}
	if !ok {
		slog.Debug("cache miss", "key", key)
		return false
	}

	// Неизвестные поля означают, что значение записано другой версией сервиса, его пересчитываем.
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		slog.Warn("cache value is broken", "key", key, "err", err)
		return false
	}
	slog.Debug("cache hit", "key", key)
	return true
}

func writeCache(ctx context.Context, c Cache, key string, v any, ttl time.Duration) {
	data, err := json.Marshal(v)
	if err != nil {
		slog.Warn("marshal cache value", "key", key, "err", err)
		return
	}
	if err := c.Set(ctx, key, data, ttl); err != nil {
		slog.Warn("cache set failed", "key", key, "err", err)
		return
	}
	slog.Debug("cache set", "key", key, "ttl", ttl.String())
}
