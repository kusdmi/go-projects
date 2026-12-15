package cache

import (
	"context"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/testutil"
	"github.com/redis/go-redis/v9"
	"github.com/testcontainers/testcontainers-go"
	tcredis "github.com/testcontainers/testcontainers-go/modules/redis"
)

// startRedis запускает отдельный Redis в контейнере на время теста и возвращает его адрес.
// Без Docker тест пропускается.
func startRedis(t *testing.T) string {
	t.Helper()
	testcontainers.SkipIfProviderIsNotHealthy(t)

	ctx := context.Background()
	ctr, err := tcredis.Run(ctx, "redis:7-alpine")
	testcontainers.CleanupContainer(t, ctr)
	if err != nil {
		t.Fatalf("start redis container: %v", err)
	}
	addr, err := ctr.Endpoint(ctx, "")
	if err != nil {
		t.Fatalf("redis endpoint: %v", err)
	}
	return addr
}

func connect(t *testing.T, addr string) *redis.Client {
	t.Helper()
	client, err := Connect(context.Background(), addr, "", 0)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(func() { client.Close() })
	return client
}

func TestRedisHitMissTTL(t *testing.T) {
	ctx := context.Background()
	client := connect(t, startRedis(t))
	m := NewMetrics(prometheus.NewRegistry())
	c := New(client, "reports", m)

	if _, ok, err := c.Get(ctx, "report:summary:1:v0:2025-09-01:2025-09-30"); err != nil || ok {
		t.Fatalf("expected miss, got ok=%v err=%v", ok, err)
	}
	if err := c.Set(ctx, "report:summary:1:v0:2025-09-01:2025-09-30", []byte(`{"Total":100}`), time.Second); err != nil {
		t.Fatalf("set: %v", err)
	}
	val, ok, err := c.Get(ctx, "report:summary:1:v0:2025-09-01:2025-09-30")
	if err != nil || !ok || string(val) != `{"Total":100}` {
		t.Fatalf("expected hit with stored value, got %q ok=%v err=%v", val, ok, err)
	}

	ttl, err := client.PTTL(ctx, "report:summary:1:v0:2025-09-01:2025-09-30").Result()
	if err != nil {
		t.Fatal(err)
	}
	if ttl <= 0 || ttl > time.Second {
		t.Errorf("expected ttl in (0, 1s], got %v", ttl)
	}

	time.Sleep(1100 * time.Millisecond)
	if _, ok, err := c.Get(ctx, "report:summary:1:v0:2025-09-01:2025-09-30"); err != nil || ok {
		t.Fatalf("expected miss after ttl, got ok=%v err=%v", ok, err)
	}

	if got := testutil.ToFloat64(m.lookups.WithLabelValues("reports", "hit")); got != 1 {
		t.Errorf("expected 1 hit, got %v", got)
	}
	if got := testutil.ToFloat64(m.lookups.WithLabelValues("reports", "miss")); got != 2 {
		t.Errorf("expected 2 misses, got %v", got)
	}
}

// Зависший Redis изображаем командой CLIENT PAUSE: сервер принимает команды, но не отвечает.
// Запрос должен упасть по таймауту клиента, следующие — сразу пропускать Redis,
// а после паузы кеш должен заработать сам.
func TestRedisHangingServer(t *testing.T) {
	ctx := context.Background()
	addr := startRedis(t)
	client := connect(t, addr)
	m := NewMetrics(prometheus.NewRegistry())
	c := New(client, "budgets", m)
	c.cooldown = 300 * time.Millisecond

	if err := c.Set(ctx, "budgets:all:1:v0", []byte("[]"), time.Minute); err != nil {
		t.Fatal(err)
	}

	admin := connect(t, addr)
	if err := admin.Do(ctx, "CLIENT", "PAUSE", "1500", "ALL").Err(); err != nil {
		t.Fatalf("client pause: %v", err)
	}

	start := time.Now()
	if _, _, err := c.Get(ctx, "budgets:all:1:v0"); err == nil {
		t.Fatal("expected timeout error from paused Redis")
	}
	if d := time.Since(start); d > time.Second {
		t.Errorf("get must fail by read timeout, took %v", d)
	}
	if got := testutil.ToFloat64(m.errors.WithLabelValues("budgets", "get")); got != 1 {
		t.Errorf("expected 1 get error, got %v", got)
	}

	start = time.Now()
	if _, ok, err := c.Get(ctx, "budgets:all:1:v0"); err != nil || ok {
		t.Fatalf("paused cache must answer miss, got ok=%v err=%v", ok, err)
	}
	if d := time.Since(start); d > 50*time.Millisecond {
		t.Errorf("paused cache must not wait for Redis, took %v", d)
	}

	deadline := time.Now().Add(5 * time.Second)
	for {
		_, ok, err := c.Get(ctx, "budgets:all:1:v0")
		if err == nil && ok {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("cache did not recover after pause, last ok=%v err=%v", ok, err)
		}
		time.Sleep(100 * time.Millisecond)
	}
}
