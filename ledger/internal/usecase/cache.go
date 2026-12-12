package usecase

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"time"
)

type ReportCache interface {
	Get(ctx context.Context, key string) ([]byte, bool, error)
	Set(ctx context.Context, key string, value []byte, ttl time.Duration) error
	// DeleteMatch удаляет ключи по glob-шаблону и возвращает удалённые.
	DeleteMatch(ctx context.Context, pattern string) ([]string, error)
}

type BudgetCache interface {
	Get(ctx context.Context, key string) ([]byte, bool, error)
	Set(ctx context.Context, key string, value []byte, ttl time.Duration) error
	Delete(ctx context.Context, keys ...string) error
}

// Caches — кеши сервиса. Нулевое значение (или nil в поле кеша) — работа без кеша,
// например когда Redis недоступен при старте.
type Caches struct {
	Reports    ReportCache
	ReportTTL  time.Duration
	Budgets    BudgetCache
	BudgetsTTL time.Duration
}

type cacheReadWriter interface {
	Get(ctx context.Context, key string) ([]byte, bool, error)
	Set(ctx context.Context, key string, value []byte, ttl time.Duration) error
}

// readCache читает JSON из кеша в v. Ошибки кеша только логируются: при false значение берётся из БД.
func readCache(ctx context.Context, c cacheReadWriter, key string, v any) bool {
	if c == nil {
		return false
	}
	data, ok, err := c.Get(ctx, key)
	if err != nil {
		slog.Warn("cache get failed", "key", key, "err", err)
		return false
	}
	if !ok {
		slog.Info("cache miss", "key", key)
		return false
	}

	// Неизвестные поля означают, что значение записано другой версией сервиса, его пересчитываем.
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		slog.Warn("cache value is broken", "key", key, "err", err)
		return false
	}
	slog.Info("cache hit", "key", key)
	return true
}

func writeCache(ctx context.Context, c cacheReadWriter, key string, v any, ttl time.Duration) {
	if c == nil {
		return
	}
	data, err := json.Marshal(v)
	if err != nil {
		slog.Warn("marshal cache value", "key", key, "err", err)
		return
	}
	if err := c.Set(ctx, key, data, ttl); err != nil {
		slog.Warn("cache set failed", "key", key, "err", err)
		return
	}
	slog.Info("cache set", "key", key, "ttl", ttl.String())
}
