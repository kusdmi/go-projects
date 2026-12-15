package usecase

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"example.com/finance/ledger/internal/domain"
)

func TestSetBudget(t *testing.T) {
	tests := []struct {
		name      string
		in        domain.Budget
		want      string
		wantErr   bool
		wantSaved int
	}{
		{"normalizes category", domain.Budget{UserID: 1, Category: "  Food ", Limit: 500000}, "food", false, 1},
		{"invalid limit", domain.Budget{UserID: 1, Category: "food", Limit: 0}, "", true, 0},
		{"blank category", domain.Budget{UserID: 1, Category: "  ", Limit: 500000}, "", true, 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			budgets := &fakeBudgets{}
			svc := newService(budgets, &fakeTransactions{}, Caches{})

			got, err := svc.SetBudget(context.Background(), tt.in)
			if (err != nil) != tt.wantErr {
				t.Fatalf("SetBudget() error = %v, wantErr %v", err, tt.wantErr)
			}
			if got.Category != tt.want {
				t.Errorf("expected category %q, got %q", tt.want, got.Category)
			}
			if len(budgets.items) != tt.wantSaved {
				t.Errorf("expected %d saved budgets, got %d", tt.wantSaved, len(budgets.items))
			}
		})
	}
}

func TestListBudgetsCache(t *testing.T) {
	ctx := context.Background()
	budgets := &fakeBudgets{items: []domain.Budget{
		{UserID: 1, Category: "food", Limit: 500000},
		{UserID: 2, Category: "taxi", Limit: 100000},
	}}
	cache := &fakeCache{}
	svc := newService(budgets, &fakeTransactions{}, Caches{Budgets: cache, BudgetsTTL: 20 * time.Second})

	first, err := svc.ListBudgets(ctx, 1)
	if err != nil {
		t.Fatalf("first call: %v", err)
	}
	if budgets.listCalls != 1 {
		t.Fatalf("cache miss must query repository once, got %d calls", budgets.listCalls)
	}
	if _, ok := cache.data["budgets:all:1:v0"]; !ok {
		t.Fatalf("budgets were not written to cache, keys: %v", cache.data)
	}
	if cache.ttl != 20*time.Second {
		t.Errorf("expected ttl 20s, got %v", cache.ttl)
	}

	second, err := svc.ListBudgets(ctx, 1)
	if err != nil {
		t.Fatalf("second call: %v", err)
	}
	if budgets.listCalls != 1 {
		t.Errorf("cache hit must not query repository, got %d calls", budgets.listCalls)
	}
	if !reflect.DeepEqual(first, second) {
		t.Errorf("cached budgets differ: %+v, want %+v", second, first)
	}

	if _, err := svc.ListBudgets(ctx, 2); err != nil {
		t.Fatal(err)
	}
	if budgets.listCalls != 2 {
		t.Errorf("another user must not get cached budgets, repository calls: %d", budgets.listCalls)
	}
}

func TestListBudgetsCacheError(t *testing.T) {
	budgets := &fakeBudgets{items: []domain.Budget{{UserID: 1, Category: "food", Limit: 500000}}}
	svc := newService(budgets, &fakeTransactions{}, Caches{Budgets: &fakeCache{getErr: errors.New("redis down")}, BudgetsTTL: time.Second})

	got, err := svc.ListBudgets(context.Background(), 1)
	if err != nil {
		t.Fatalf("cache error must not fail the request: %v", err)
	}
	if len(got) != 1 {
		t.Errorf("expected budgets from repository, got %+v", got)
	}
}

func TestSetBudgetInvalidatesBudgetsCache(t *testing.T) {
	ctx := context.Background()
	budgets := &fakeBudgets{}
	cache := &fakeCache{}
	svc := newService(budgets, &fakeTransactions{}, Caches{Budgets: cache, BudgetsTTL: time.Minute})

	if _, err := svc.ListBudgets(ctx, 1); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ListBudgets(ctx, 2); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SetBudget(ctx, domain.Budget{UserID: 1, Category: "food", Limit: 500000}); err != nil {
		t.Fatal(err)
	}

	got, err := svc.ListBudgets(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	if budgets.listCalls != 3 || len(got) != 1 {
		t.Errorf("list after SetBudget must come from repository, calls %d, budgets %+v", budgets.listCalls, got)
	}
	if _, ok := cache.data["budgets:all:1:v1"]; !ok {
		t.Errorf("list must be cached under the new version, keys: %v", cache.data)
	}

	if _, err := svc.ListBudgets(ctx, 2); err != nil {
		t.Fatal(err)
	}
	if budgets.listCalls != 3 {
		t.Errorf("SetBudget of user 1 must keep cache of user 2, repository calls: %d", budgets.listCalls)
	}
}

func TestSetBudgetKeepsCacheOnError(t *testing.T) {
	ctx := context.Background()
	budgets := &fakeBudgets{}
	svc := newService(budgets, &fakeTransactions{}, Caches{Budgets: &fakeCache{}, BudgetsTTL: time.Minute})

	if _, err := svc.ListBudgets(ctx, 1); err != nil {
		t.Fatal(err)
	}
	budgets.err = errors.New("connection refused")
	if _, err := svc.SetBudget(ctx, domain.Budget{UserID: 1, Category: "food", Limit: 500000}); err == nil {
		t.Fatal("expected error")
	}
	budgets.err = nil

	if _, err := svc.ListBudgets(ctx, 1); err != nil {
		t.Fatal(err)
	}
	if budgets.listCalls != 1 {
		t.Errorf("failed SetBudget must keep cache, repository calls: %d", budgets.listCalls)
	}
}

func TestSetBudgetInvalidatesReports(t *testing.T) {
	ctx := context.Background()
	txs := &fakeTransactions{summary: map[string]int64{"food": 200000}}
	cache := &fakeCache{}
	svc := newService(&fakeBudgets{}, txs, Caches{Reports: cache, ReportTTL: time.Minute, Budgets: cache, BudgetsTTL: time.Minute})

	if _, err := svc.GetReportSummary(ctx, 1, "2025-09-01", "2025-09-30"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SetBudget(ctx, domain.Budget{UserID: 1, Category: "food", Limit: 400000}); err != nil {
		t.Fatal(err)
	}

	report, err := svc.GetReportSummary(ctx, 1, "2025-09-01", "2025-09-30")
	if err != nil {
		t.Fatal(err)
	}
	if txs.summaryCalls != 2 {
		t.Errorf("report after SetBudget must be rebuilt, repository calls: %d", txs.summaryCalls)
	}
	if len(report.Categories) != 1 || report.Categories[0].Limit != 400000 {
		t.Errorf("report must include the new budget, got %+v", report)
	}
}

func TestListBudgetsVersionError(t *testing.T) {
	budgets := &fakeBudgets{items: []domain.Budget{{UserID: 1, Category: "food", Limit: 1000}}}
	txs := &fakeTransactions{}
	cache := &fakeCache{}
	snaps := &fakeSnapshots{budgets: budgets, txs: txs, versionErr: errors.New("connection reset")}
	svc := New(budgets, txs, snaps, Caches{Budgets: cache, BudgetsTTL: time.Minute})

	got, err := svc.ListBudgets(context.Background(), 1)
	if err != nil {
		t.Fatalf("version error must not fail the list: %v", err)
	}
	if len(got) != 1 || cache.versionFailed != 1 {
		t.Errorf("expected list from db and counted version error, got %+v and %d", got, cache.versionFailed)
	}
}
