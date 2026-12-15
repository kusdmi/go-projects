package cache

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/redis/go-redis/v9"
)

// Connect подключается к Redis и проверяет соединение командой PING.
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
		client.Close()
		return nil, fmt.Errorf("ping redis: %w", err)
	}

	slog.Info("redis connected", "addr", addr, "db", db)
	return client, nil
}

// Redis — кеш поверх go-redis, значения хранятся как есть (у нас JSON-строки).
// Каждый экземпляр считает свои обращения в метриках под меткой name.
type Redis struct {
	client  *redis.Client
	name    string
	metrics *Metrics
}

func New(client *redis.Client, name string, metrics *Metrics) *Redis {
	return &Redis{client: client, name: name, metrics: metrics}
}

// Get возвращает ok=false, если ключа нет.
func (r *Redis) Get(ctx context.Context, key string) ([]byte, bool, error) {
	val, err := r.client.Get(ctx, key).Bytes()
	if errors.Is(err, redis.Nil) {
		r.metrics.lookups.WithLabelValues(r.name, "miss").Inc()
		return nil, false, nil
	}
	if err != nil {
		r.metrics.errors.WithLabelValues(r.name, "get").Inc()
		return nil, false, fmt.Errorf("redis get %s: %w", key, err)
	}
	r.metrics.lookups.WithLabelValues(r.name, "hit").Inc()
	return val, true, nil
}

func (r *Redis) Set(ctx context.Context, key string, value []byte, ttl time.Duration) error {
	if err := r.client.Set(ctx, key, value, ttl).Err(); err != nil {
		r.metrics.errors.WithLabelValues(r.name, "set").Inc()
		return fmt.Errorf("redis set %s: %w", key, err)
	}
	return nil
}
