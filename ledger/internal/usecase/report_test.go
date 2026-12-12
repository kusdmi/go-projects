package usecase

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"example.com/finance/ledger/internal/domain"
)

func TestGetReportSummary(t *testing.T) {
	txs := &fakeTransactions{summary: map[string]int64{"food": 45050, "taxi": 30000}}
	budgets := &fakeBudgets{items: []domain.Budget{
		{UserID: 1, Category: "food", Limit: 100000},
		{UserID: 2, Category: "taxi", Limit: 100},
	}}
	svc := New(budgets, txs, Caches{})

	got, err := svc.GetReportSummary(context.Background(), 1, "2025-09-01", "2025-09-30")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := domain.Report{From: "2025-09-01", To: "2025-09-30", Months: 1, Total: 75050, Categories: []domain.CategorySummary{
		{Category: "food", Spent: 45050, Limit: 100000, Percent: 45.05},
		{Category: "taxi", Spent: 30000},
	}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("unexpected report:\n%+v\nwant\n%+v", got, want)
	}
}

func TestGetReportSummaryInvalidPeriod(t *testing.T) {
	txs := &fakeTransactions{}
	svc := New(&fakeBudgets{}, txs, Caches{})

	_, err := svc.GetReportSummary(context.Background(), 1, "2025-09-30", "2025-09-01")
	var ve *domain.ValidationError
	if !errors.As(err, &ve) {
		t.Fatalf("expected validation error, got %v", err)
	}
	if txs.summaryCalls != 0 {
		t.Error("invalid period must not reach repository")
	}
}

func TestGetReportSummaryCache(t *testing.T) {
	ctx := context.Background()
	txs := &fakeTransactions{summary: map[string]int64{"food": 200000}}
	budgets := &fakeBudgets{items: []domain.Budget{{UserID: 1, Category: "food", Limit: 400000}}}
	cache := &fakeCache{}
	svc := New(budgets, txs, Caches{Reports: cache, ReportTTL: 30 * time.Second})

	first, err := svc.GetReportSummary(ctx, 1, "2025-09-01", "2025-09-30")
	if err != nil {
		t.Fatalf("first call: %v", err)
	}
	if txs.summaryCalls != 1 {
		t.Fatalf("cache miss must query repository once, got %d calls", txs.summaryCalls)
	}
	if _, ok := cache.data["report:summary:1:2025-09-01:2025-09-30"]; !ok {
		t.Fatalf("report was not written to cache, keys: %v", cache.data)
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
	if !reflect.DeepEqual(first, second) {
		t.Errorf("cached report differs:\n%+v\n%+v", second, first)
	}
}

func TestGetReportSummaryIgnoresOldCacheFormat(t *testing.T) {
	txs := &fakeTransactions{summary: map[string]int64{"food": 200000}}
	cache := &fakeCache{data: map[string][]byte{
		"report:summary:1:2025-09-01:2025-09-30": []byte(`{"food":100}`),
	}}
	svc := New(&fakeBudgets{}, txs, Caches{Reports: cache, ReportTTL: time.Minute})

	report, err := svc.GetReportSummary(context.Background(), 1, "2025-09-01", "2025-09-30")
	if err != nil {
		t.Fatal(err)
	}
	if txs.summaryCalls != 1 || report.Total != 200000 {
		t.Errorf("old cache value must be recalculated, calls %d, report %+v", txs.summaryCalls, report)
	}
}

func TestGetReportSummaryCacheError(t *testing.T) {
	txs := &fakeTransactions{summary: map[string]int64{"food": 200000}}
	svc := New(&fakeBudgets{}, txs, Caches{Reports: &fakeCache{getErr: errors.New("redis down")}, ReportTTL: time.Second})

	report, err := svc.GetReportSummary(context.Background(), 1, "2025-09-01", "2025-09-30")
	if err != nil {
		t.Fatalf("cache error must not fail the report: %v", err)
	}
	if report.Total != 200000 {
		t.Errorf("unexpected report: %+v", report)
	}
}

func TestGetReportSummaryCacheIsPerUser(t *testing.T) {
	ctx := context.Background()
	txs := &fakeTransactions{summary: map[string]int64{"food": 200000}}
	svc := New(&fakeBudgets{}, txs, Caches{Reports: &fakeCache{}, ReportTTL: time.Minute})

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

func TestGetReportSummaryBudgetsError(t *testing.T) {
	dbErr := errors.New("connection refused")
	svc := New(&fakeBudgets{err: dbErr}, &fakeTransactions{}, Caches{})

	if _, err := svc.GetReportSummary(context.Background(), 1, "2025-09-01", "2025-09-30"); !errors.Is(err, dbErr) {
		t.Errorf("expected wrapped db error, got %v", err)
	}
}
