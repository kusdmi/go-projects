package cache

import (
	"context"
	"io"
	"net"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/testutil"
	"github.com/redis/go-redis/v9"
	"github.com/testcontainers/testcontainers-go"
	tcredis "github.com/testcontainers/testcontainers-go/modules/redis"
)

// startRedis запускает отдельный Redis в контейнере на время теста и возвращает его адрес.
// Без Docker и в make test (-short) тест пропускается, контейнеры запускает make test-integration.
func startRedis(t *testing.T) string {
	t.Helper()
	if testing.Short() {
		t.Skip("Redis container tests are skipped in -short mode, run make test-integration")
	}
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
	c := New(client, "report", m)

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

	if got := testutil.ToFloat64(m.hits.WithLabelValues("report")); got != 1 {
		t.Errorf("expected 1 hit, got %v", got)
	}
	if got := testutil.ToFloat64(m.misses.WithLabelValues("report")); got != 2 {
		t.Errorf("expected 2 misses, got %v", got)
	}
}

// Кеш не разбирает ключи, поэтому изоляцию пользователей и смену версии даёт сам ключ:
// значение одного пользователя и одной версии не читается по ключу другого.
func TestRedisKeysAreIsolated(t *testing.T) {
	ctx := context.Background()
	c := New(connect(t, startRedis(t)), "report", NewMetrics(prometheus.NewRegistry()))

	if err := c.Set(ctx, "report:summary:1:v3:2025-09-01:2025-09-30", []byte(`{"Total":100}`), time.Minute); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{
		"report:summary:2:v3:2025-09-01:2025-09-30",
		"report:summary:1:v4:2025-09-01:2025-09-30",
		"report:summary:1:v3:2025-09-01:2025-09-29",
	} {
		if _, ok, err := c.Get(ctx, key); err != nil || ok {
			t.Errorf("%s: expected miss, got ok=%v err=%v", key, ok, err)
		}
	}
	if _, ok, err := c.Get(ctx, "report:summary:1:v3:2025-09-01:2025-09-30"); err != nil || !ok {
		t.Errorf("expected hit for own key, got ok=%v err=%v", ok, err)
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

// proxy принимает соединения на listenAddr и пересылает их в target.
func proxy(t *testing.T, listenAddr, target string) {
	t.Helper()
	lis, err := net.Listen("tcp", listenAddr)
	if err != nil {
		t.Fatalf("listen %s: %v", listenAddr, err)
	}
	t.Cleanup(func() { lis.Close() })

	go func() {
		for {
			conn, err := lis.Accept()
			if err != nil {
				return
			}
			go func() {
				defer conn.Close()
				up, err := net.Dial("tcp", target)
				if err != nil {
					return
				}
				defer up.Close()
				go io.Copy(up, conn)
				io.Copy(conn, up)
			}()
		}
	}()
}

// Redis недоступен при старте сервиса и появляется позже по тому же адресу:
// кеш начинает работать с тем же клиентом, без перезапуска.
func TestRedisAppearsAfterStart(t *testing.T) {
	ctx := context.Background()
	redisAddr := startRedis(t)
	addr := closedAddr(t)

	client, err := Connect(ctx, addr, "", 0)
	if err == nil {
		t.Fatal("expected ping error while Redis is not there yet")
	}
	t.Cleanup(func() { client.Close() })
	m := NewMetrics(prometheus.NewRegistry())
	c := New(client, "report", m)
	c.cooldown = 100 * time.Millisecond

	if _, _, err := c.Get(ctx, "k"); err == nil {
		t.Fatal("expected get error while Redis is not there yet")
	}

	proxy(t, addr, redisAddr)
	time.Sleep(c.cooldown)

	if err := c.Set(ctx, "k", []byte("v"), time.Minute); err != nil {
		t.Fatalf("set after Redis appeared: %v", err)
	}
	if val, ok, err := c.Get(ctx, "k"); err != nil || !ok || string(val) != "v" {
		t.Fatalf("expected hit after Redis appeared, got %q ok=%v err=%v", val, ok, err)
	}
	if got := testutil.ToFloat64(m.hits.WithLabelValues("report")); got != 1 {
		t.Errorf("expected 1 hit, got %v", got)
	}
}
