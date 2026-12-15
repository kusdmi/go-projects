package usecase

import (
	"context"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/redis/go-redis/v9"
	"github.com/testcontainers/testcontainers-go"
	tcredis "github.com/testcontainers/testcontainers-go/modules/redis"

	"example.com/finance/ledger/internal/cache"
	"example.com/finance/ledger/internal/domain"
)

// redisCaches поднимает Redis в контейнере и возвращает кеши сервиса поверх него, клиент для проверки
// ключей и сам контейнер. Без Docker и в make test (-short) тест пропускается.
func redisCaches(t *testing.T) (Caches, *redis.Client, *tcredis.RedisContainer) {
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
	client, err := cache.Connect(ctx, addr, "", 0)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(func() { client.Close() })

	m := cache.NewMetrics(prometheus.NewRegistry())
	return Caches{
		Reports:    cache.New(client, "report", m),
		ReportTTL:  30 * time.Second,
		Budgets:    cache.New(client, "budgets", m),
		BudgetsTTL: 20 * time.Second,
	}, client, ctr
}

func keys(t *testing.T, client *redis.Client) []string {
	t.Helper()
	ks, err := client.Keys(context.Background(), "*").Result()
	if err != nil {
		t.Fatal(err)
	}
	return ks
}

func TestRedisReportCache(t *testing.T) {
	ctx := context.Background()
	caches, client, _ := redisCaches(t)
	budgets := &fakeBudgets{}
	txs := &fakeTransactions{summary: map[string]int64{"food": 100}}
	svc := newService(budgets, txs, caches)

	report := func(userID int64) {
		t.Helper()
		if _, err := svc.GetReportSummary(ctx, userID, "2025-09-01", "2025-09-30"); err != nil {
			t.Fatal(err)
		}
	}

	report(1)
	report(1)
	if txs.summaryCalls != 1 {
		t.Fatalf("second report must be a cache hit, repository calls: %d", txs.summaryCalls)
	}
	ttl, err := client.TTL(ctx, "report:summary:1:v0:2025-09-01:2025-09-30").Result()
	if err != nil {
		t.Fatal(err)
	}
	if ttl <= 0 || ttl > 30*time.Second {
		t.Errorf("expected report ttl in (0, 30s], got %v", ttl)
	}

	report(2)
	if txs.summaryCalls != 2 {
		t.Errorf("user 2 must not get the report of user 1, repository calls: %d", txs.summaryCalls)
	}

	tx := domain.Transaction{UserID: 1, Amount: 100, Category: "food", Date: "2025-09-10"}
	if err := svc.AddTransaction(ctx, &tx); err != nil {
		t.Fatal(err)
	}
	report(1)
	report(2)
	if txs.summaryCalls != 3 {
		t.Errorf("only the report of user 1 must be rebuilt after AddTransaction, repository calls: %d", txs.summaryCalls)
	}
	if _, err := client.Get(ctx, "report:summary:1:v1:2025-09-01:2025-09-30").Result(); err != nil {
		t.Errorf("report must be cached under the new version: %v (keys %v)", err, keys(t, client))
	}

	if _, err := svc.SetBudget(ctx, domain.Budget{UserID: 1, Category: "food", Limit: 1000}); err != nil {
		t.Fatal(err)
	}
	report(1)
	if txs.summaryCalls != 4 {
		t.Errorf("report must be rebuilt after SetBudget, repository calls: %d", txs.summaryCalls)
	}
}

func TestRedisBudgetsCache(t *testing.T) {
	ctx := context.Background()
	caches, client, _ := redisCaches(t)
	budgets := &fakeBudgets{}
	svc := newService(budgets, &fakeTransactions{}, caches)

	list := func(userID int64) []domain.Budget {
		t.Helper()
		got, err := svc.ListBudgets(ctx, userID)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}

	list(1)
	list(1)
	list(2)
	if budgets.listCalls != 2 {
		t.Fatalf("expected one repository call per user, got %d", budgets.listCalls)
	}
	ttl, err := client.TTL(ctx, "budgets:all:1:v0").Result()
	if err != nil {
		t.Fatal(err)
	}
	if ttl <= 0 || ttl > 20*time.Second {
		t.Errorf("expected budgets ttl in (0, 20s], got %v", ttl)
	}

	if _, err := svc.SetBudget(ctx, domain.Budget{UserID: 1, Category: "food", Limit: 1000}); err != nil {
		t.Fatal(err)
	}
	if got := list(1); len(got) != 1 || got[0].Limit != 1000 {
		t.Errorf("list after SetBudget must include the new budget, got %+v", got)
	}
	list(2)
	if budgets.listCalls != 3 {
		t.Errorf("SetBudget of user 1 must rebuild only their list, repository calls: %d", budgets.listCalls)
	}
}

func TestRedisDownReportFromDB(t *testing.T) {
	ctx := context.Background()
	caches, _, ctr := redisCaches(t)
	txs := &fakeTransactions{summary: map[string]int64{"food": 100}}
	svc := newService(&fakeBudgets{}, txs, caches)

	if _, err := svc.GetReportSummary(ctx, 1, "2025-09-01", "2025-09-30"); err != nil {
		t.Fatal(err)
	}
	if err := ctr.Stop(ctx, nil); err != nil {
		t.Fatalf("stop redis: %v", err)
	}

	txs.summary = map[string]int64{"food": 300}
	report, err := svc.GetReportSummary(ctx, 1, "2025-09-01", "2025-09-30")
	if err != nil {
		t.Fatalf("report must be built from db when Redis is down: %v", err)
	}
	if report.Total != 300 || txs.summaryCalls != 2 {
		t.Errorf("expected report from db, got total %d after %d repository calls", report.Total, txs.summaryCalls)
	}
}
