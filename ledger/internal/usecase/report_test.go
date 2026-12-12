package usecase

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestGetReportSummaryCache(t *testing.T) {
	ctx := context.Background()
	txs := &fakeTransactions{summary: map[string]int64{"food": 200000}}
	cache := &fakeCache{}
	svc := New(&fakeBudgets{}, txs, cache, 30*time.Second)

	first, err := svc.GetReportSummary(ctx, 1, "2025-09-01", "2025-09-30")
	if err != nil {
		t.Fatalf("first call: %v", err)
	}
	if txs.summaryCalls != 1 {
		t.Fatalf("cache miss must query repository once, got %d calls", txs.summaryCalls)
	}
	if _, ok := cache.data["report:summary:1:2025-09-01:2025-09-30"]; !ok {
		t.Fatalf("summary was not written to cache, keys: %v", cache.data)
	}
	if cache.ttl != 30*time.Second {
		t.Errorf("expected ttl 30s, got %v", cache.ttl)
	}

	second, err := svc.GetReportSummary(ctx, 1, "2025-09-01", "2025-09-30")
	if err != nil {
		t.Fatalf("second call: %v", err)
	}
	if txs.summaryCalls != 1 {
		t.Errorf("cache hit must not query repository, got %d calls", txs.summaryCalls)
	}
	if second["food"] != first["food"] {
		t.Errorf("cached summary differs: %v vs %v", second, first)
	}
}

func TestGetReportSummaryCacheError(t *testing.T) {
	txs := &fakeTransactions{summary: map[string]int64{"food": 200000}}
	svc := New(&fakeBudgets{}, txs, &fakeCache{getErr: errors.New("redis down")}, time.Second)

	summary, err := svc.GetReportSummary(context.Background(), 1, "2025-09-01", "2025-09-30")
	if err != nil {
		t.Fatalf("cache error must not fail the report: %v", err)
	}
	if summary["food"] != 200000 {
		t.Errorf("unexpected summary: %v", summary)
	}
}

func TestGetReportSummaryCacheIsPerUser(t *testing.T) {
	ctx := context.Background()
	txs := &fakeTransactions{summary: map[string]int64{"food": 200000}}
	svc := New(&fakeBudgets{}, txs, &fakeCache{}, time.Minute)

	if _, err := svc.GetReportSummary(ctx, 1, "2025-09-01", "2025-09-30"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.GetReportSummary(ctx, 2, "2025-09-01", "2025-09-30"); err != nil {
		t.Fatal(err)
	}
	if txs.summaryCalls != 2 {
		t.Errorf("another user must not get a cached report, repository calls: %d", txs.summaryCalls)
	}
}
