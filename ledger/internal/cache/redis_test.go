package cache

import (
	"context"
	"net"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/testutil"
)

// closedAddr возвращает адрес, на котором точно никто не слушает.
func closedAddr(t *testing.T) string {
	t.Helper()
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := lis.Addr().String()
	lis.Close()
	return addr
}

func TestUnavailableRedisAtStart(t *testing.T) {
	ctx := context.Background()
	client, err := Connect(ctx, closedAddr(t), "", 0)
	if err == nil {
		t.Fatal("expected ping error")
	}
	if client == nil {
		t.Fatal("client must be returned even when ping fails")
	}
	defer client.Close()

	m := NewMetrics(prometheus.NewRegistry())
	c := New(client, "reports", m)

	if _, _, err := c.Get(ctx, "k"); err == nil {
		t.Fatal("expected get error")
	}
	if got := testutil.ToFloat64(m.errors.WithLabelValues("reports", "get")); got != 1 {
		t.Errorf("expected 1 get error, got %v", got)
	}

	start := time.Now()
	_, ok, err := c.Get(ctx, "k")
	if err != nil || ok {
		t.Fatalf("paused cache must answer miss without error, got ok=%v err=%v", ok, err)
	}
	if err := c.Set(ctx, "k", []byte("v"), time.Second); err != nil {
		t.Fatalf("paused cache must skip set, got %v", err)
	}
	if d := time.Since(start); d > 50*time.Millisecond {
		t.Errorf("paused cache must not touch Redis, took %v", d)
	}
	if got := testutil.ToFloat64(m.lookups.WithLabelValues("reports", "skipped")); got != 1 {
		t.Errorf("expected 1 skipped lookup, got %v", got)
	}
}

func TestCanceledRequestDoesNotPauseCache(t *testing.T) {
	client, _ := Connect(context.Background(), closedAddr(t), "", 0)
	defer client.Close()
	c := New(client, "reports", NewMetrics(prometheus.NewRegistry()))

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, _, err := c.Get(ctx, "k"); err == nil {
		t.Fatal("expected error for canceled context")
	}
	if c.paused() {
		t.Error("request canceled by the caller must not pause the cache")
	}
}
