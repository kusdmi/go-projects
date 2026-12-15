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
	// VersionFailed отмечает в метриках, что версию данных прочитать не удалось и кеш пропущен.
	VersionFailed()
}

// Caches — кеши сервиса. Нулевое значение (или nil в поле кеша) — работа без кеша.
type Caches struct {
	Reports    Cache
	ReportTTL  time.Duration
	Budgets    Cache
	BudgetsTTL time.Duration
}

// cacheVersion возвращает версию данных пользователя для ключа кеша. Если версию прочитать
// не удалось, кеш пропускается: значение посчитается из БД и запишется под версией снимка.
func (s *Service) cacheVersion(ctx context.Context, c Cache, userID int64) (int64, bool) {
	version, err := s.snapshots.Version(ctx, userID)
	if err != nil {
		c.VersionFailed()
		slog.Warn("read cache version", "user_id", userID, "err", err)
		return 0, false
	}
	return version, true
}

// readCache читает JSON из кеша в v. Ошибки кеша только логируются: при false значение берётся из БД.
// Строки hit/miss/set пишет в лог сама реализация кеша, она знает, обращалась ли к Redis.
func readCache(ctx context.Context, c Cache, key string, v any) bool {
	data, ok, err := c.Get(ctx, key)
	if err != nil {
		slog.Warn("cache get failed", "key", key, "err", err)
		return false
	}
	if !ok {
		return false
	}

	// Неизвестные поля означают, что значение записано другой версией сервиса, его пересчитываем.
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		slog.Warn("cache value is broken", "key", key, "err", err)
		return false
	}
	return true
}

// cacheWriteTimeout ограничивает запись в кеш, которая не зависит от отмены запроса.
// Больше таймаута клиента Redis, чтобы зависший Redis обнаруживал сам кеш и ставил паузу.
const cacheWriteTimeout = time.Second

// writeCache пишет значение в кеш. Значение уже посчитано, и отмена клиентского запроса
// не должна помешать его сохранить, поэтому контекст запроса не отменяет запись.
func writeCache(ctx context.Context, c Cache, key string, v any, ttl time.Duration) {
	data, err := json.Marshal(v)
	if err != nil {
		slog.Warn("marshal cache value", "key", key, "err", err)
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), cacheWriteTimeout)
	defer cancel()
	if err := c.Set(ctx, key, data, ttl); err != nil {
		slog.Warn("cache set failed", "key", key, "err", err)
	}
}
