package cache

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync/atomic"
	"time"

	"github.com/redis/go-redis/v9"
)

// Connect создаёт клиент Redis и проверяет соединение командой PING. Клиент возвращается
// и вместе с ошибкой PING: go-redis подключается при каждом запросе заново, поэтому
// кеш заработает, когда Redis станет доступен, без перезапуска сервиса.
//
// Таймауты короткие, повторов нет: кеш необязателен, и если Redis пропал,
// запрос должен сразу идти в БД, а не ждать переподключения.
func Connect(ctx context.Context, addr, password string, db int) (*redis.Client, error) {
	client := redis.NewClient(&redis.Options{
		Addr:          addr,
		Password:      password,
		DB:            db,
		DialTimeout:   time.Second,
		ReadTimeout:   500 * time.Millisecond,
		WriteTimeout:  500 * time.Millisecond,
		MaxRetries:    -1,
		DialerRetries: 1,
	})

	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()

	if err := client.Ping(ctx).Err(); err != nil {
		return client, fmt.Errorf("ping redis: %w", err)
	}
	slog.Info("redis connected", "addr", addr, "db", db)
	return client, nil
}

// defaultCooldown — сколько кеш не обращается к Redis после ошибки.
const defaultCooldown = 5 * time.Second

// Redis — кеш поверх go-redis, значения хранятся как есть (у нас JSON-строки).
// Каждый экземпляр считает свои обращения в метриках под меткой name.
//
// После ошибки Redis кеш на cooldown перестаёт к нему обращаться: Get отвечает промахом,
// Set ничего не делает. Иначе при зависшем Redis каждый запрос ждал бы таймаута.
type Redis struct {
	client   *redis.Client
	name     string
	metrics  *Metrics
	cooldown time.Duration

	// pausedUntil — до какого момента (UnixNano) Redis не трогаем, failed — была ли последняя операция ошибкой.
	pausedUntil atomic.Int64
	failed      atomic.Bool
}

func New(client *redis.Client, name string, metrics *Metrics) *Redis {
	// Счётчики создаются заранее, чтобы в /metrics были и нулевые значения.
	for _, result := range []string{"hit", "miss", "skipped"} {
		metrics.lookups.WithLabelValues(name, result)
	}
	for _, op := range []string{"get", "set"} {
		metrics.errors.WithLabelValues(name, op)
	}
	return &Redis{client: client, name: name, metrics: metrics, cooldown: defaultCooldown}
}

// Get возвращает ok=false, если ключа нет или Redis сейчас пропускается после ошибки.
func (r *Redis) Get(ctx context.Context, key string) ([]byte, bool, error) {
	if r.paused() {
		r.metrics.lookups.WithLabelValues(r.name, "skipped").Inc()
		slog.Debug("cache skipped", "key", key)
		return nil, false, nil
	}
	val, err := r.client.Get(ctx, key).Bytes()
	if errors.Is(err, redis.Nil) {
		r.succeeded()
		r.metrics.lookups.WithLabelValues(r.name, "miss").Inc()
		slog.Debug("cache miss", "key", key)
		return nil, false, nil
	}
	if err != nil {
		r.fail(ctx, err)
		r.metrics.errors.WithLabelValues(r.name, "get").Inc()
		return nil, false, fmt.Errorf("redis get %s: %w", key, err)
	}
	r.succeeded()
	r.metrics.lookups.WithLabelValues(r.name, "hit").Inc()
	slog.Debug("cache hit", "key", key)
	return val, true, nil
}

func (r *Redis) Set(ctx context.Context, key string, value []byte, ttl time.Duration) error {
	if r.paused() {
		slog.Debug("cache set skipped", "key", key)
		return nil
	}
	if err := r.client.Set(ctx, key, value, ttl).Err(); err != nil {
		r.fail(ctx, err)
		r.metrics.errors.WithLabelValues(r.name, "set").Inc()
		return fmt.Errorf("redis set %s: %w", key, err)
	}
	r.succeeded()
	slog.Debug("cache set", "key", key, "ttl", ttl.String())
	return nil
}

func (r *Redis) paused() bool {
	return time.Now().UnixNano() < r.pausedUntil.Load()
}

// fail ставит паузу после ошибки Redis. Если запрос отменил сам клиент, Redis не виноват, паузы нет.
func (r *Redis) fail(ctx context.Context, err error) {
	if ctx.Err() != nil {
		return
	}
	r.pausedUntil.Store(time.Now().Add(r.cooldown).UnixNano())
	if !r.failed.Swap(true) {
		slog.Warn("redis unavailable, cache is bypassed", "cache", r.name, "cooldown", r.cooldown.String(), "err", err)
	}
}

func (r *Redis) succeeded() {
	if r.failed.Swap(false) {
		slog.Info("redis available again", "cache", r.name)
	}
}
