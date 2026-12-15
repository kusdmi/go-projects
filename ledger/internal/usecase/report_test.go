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
	svc := newService(budgets, txs, Caches{})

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
	svc := newService(&fakeBudgets{}, txs, Caches{})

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
	svc := newService(budgets, txs, Caches{Reports: cache, ReportTTL: 30 * time.Second})

	first, err := svc.GetReportSummary(ctx, 1, "2025-09-01", "2025-09-30")
	if err != nil {
		t.Fatalf("first call: %v", err)
	}
	if txs.summaryCalls != 1 {
		t.Fatalf("cache miss must query repository once, got %d calls", txs.summaryCalls)
	}
	if _, ok := cache.data["report:summary:1:v0:2025-09-01:2025-09-30"]; !ok {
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
		"report:summary:1:v0:2025-09-01:2025-09-30": []byte(`{"food":100}`),
	}}
	svc := newService(&fakeBudgets{}, txs, Caches{Reports: cache, ReportTTL: time.Minute})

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
	svc := newService(&fakeBudgets{}, txs, Caches{Reports: &fakeCache{getErr: errors.New("redis down")}, ReportTTL: time.Second})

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
	svc := newService(&fakeBudgets{}, txs, Caches{Reports: &fakeCache{}, ReportTTL: time.Minute})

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
	svc := newService(&fakeBudgets{err: dbErr}, &fakeTransactions{}, Caches{})

	if _, err := svc.GetReportSummary(context.Background(), 1, "2025-09-01", "2025-09-30"); !errors.Is(err, dbErr) {
		t.Errorf("expected wrapped db error, got %v", err)
	}
}

// staleSnapshots отдаёт данные, прочитанные до последней записи: так выглядит отчёт,
// который считался параллельно с добавлением траты.
type staleSnapshots struct {
	*fakeSnapshots
}

func (s staleSnapshots) ReportData(ctx context.Context, userID int64, from, to string) (ReportData, error) {
	data, err := s.fakeSnapshots.ReportData(ctx, userID, from, to)
	data.Version--
	return data, err
}

func TestGetReportSummaryCachesUnderSnapshotVersion(t *testing.T) {
	ctx := context.Background()
	budgets := &fakeBudgets{}
	txs := &fakeTransactions{summary: map[string]int64{"food": 100}}
	cache := &fakeCache{}
	svc := New(budgets, txs, staleSnapshots{&fakeSnapshots{budgets: budgets, txs: txs}}, Caches{Reports: cache, ReportTTL: time.Minute})

	tx := domain.Transaction{UserID: 1, Amount: 100, Category: "food", Date: "2025-09-10"}
	if err := svc.AddTransaction(ctx, &tx); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.GetReportSummary(ctx, 1, "2025-09-01", "2025-09-30"); err != nil {
		t.Fatal(err)
	}
	if _, ok := cache.data["report:summary:1:v0:2025-09-01:2025-09-30"]; !ok {
		t.Fatalf("report must be cached under the snapshot version, keys: %v", cache.data)
	}

	if _, err := svc.GetReportSummary(ctx, 1, "2025-09-01", "2025-09-30"); err != nil {
		t.Fatal(err)
	}
	if txs.summaryCalls != 2 {
		t.Errorf("stale report must not be served for the current version, repository calls: %d", txs.summaryCalls)
	}
}

func TestGetReportSummaryVersionError(t *testing.T) {
	budgets := &fakeBudgets{}
	txs := &fakeTransactions{summary: map[string]int64{"food": 200000}}
	cache := &fakeCache{}
	snaps := &fakeSnapshots{budgets: budgets, txs: txs, versionErr: errors.New("connection reset")}
	svc := New(budgets, txs, snaps, Caches{Reports: cache, ReportTTL: time.Minute})

	report, err := svc.GetReportSummary(context.Background(), 1, "2025-09-01", "2025-09-30")
	if err != nil {
		t.Fatalf("version error must not fail the report: %v", err)
	}
	if report.Total != 200000 {
		t.Errorf("unexpected report: %+v", report)
	}
	if cache.versionFailed != 1 {
		t.Errorf("version error must be counted, got %d", cache.versionFailed)
	}
	if _, ok := cache.data["report:summary:1:v0:2025-09-01:2025-09-30"]; !ok {
		t.Errorf("report must be cached under the snapshot version, keys: %v", cache.data)
	}
}

// cancelingSnapshots отменяет запрос, пока отчёт считается: клиент ушёл, не дождавшись ответа.
type cancelingSnapshots struct {
	*fakeSnapshots
	cancel context.CancelFunc
}

func (s cancelingSnapshots) ReportData(ctx context.Context, userID int64, from, to string) (ReportData, error) {
	data, err := s.fakeSnapshots.ReportData(ctx, userID, from, to)
	s.cancel()
	return data, err
}

func TestGetReportSummaryCachesAfterClientCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	budgets := &fakeBudgets{}
	txs := &fakeTransactions{summary: map[string]int64{"food": 100}}
	cache := &fakeCache{}
	snaps := cancelingSnapshots{&fakeSnapshots{budgets: budgets, txs: txs}, cancel}
	svc := New(budgets, txs, snaps, Caches{Reports: cache, ReportTTL: time.Minute})

	if _, err := svc.GetReportSummary(ctx, 1, "2025-09-01", "2025-09-30"); err != nil {
		t.Fatal(err)
	}
	if ctx.Err() == nil {
		t.Fatal("request context must be canceled by the test")
	}
	if _, ok := cache.data["report:summary:1:v0:2025-09-01:2025-09-30"]; !ok || cache.setCtxErr != nil {
		t.Errorf("report must be cached with a live context, cached=%v ctx err=%v", ok, cache.setCtxErr)
	}
}
