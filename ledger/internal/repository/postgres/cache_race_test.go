package postgres

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"example.com/finance/ledger/internal/domain"
	"example.com/finance/ledger/internal/usecase"
)

// memCache — кеш в памяти, чтобы проверить ключи с версией на настоящей БД без Redis.
type memCache struct {
	mu   sync.Mutex
	data map[string][]byte
}

func (c *memCache) Get(_ context.Context, key string) ([]byte, bool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	v, ok := c.data[key]
	return v, ok, nil
}

func (c *memCache) Set(_ context.Context, key string, value []byte, _ time.Duration) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.data[key] = value
	return nil
}

func (c *memCache) VersionFailed() {}

// Читатели всё время запрашивают отчёт и кладут его в кеш, пока писатель добавляет траты.
// Отчёт, запрошенный после завершения записи, обязан включать её, даже если параллельный
// читатель посчитал отчёт до записи и положил его в кеш после.
func TestReportCacheIsFreshAfterConcurrentWrites(t *testing.T) {
	db := openTestDB(t)
	c := &memCache{data: map[string][]byte{}}
	svc := usecase.New(NewBudgetRepository(db), NewTransactionRepository(db), NewSnapshotRepository(db), usecase.Caches{
		Reports:   c,
		ReportTTL: time.Minute,
	})
	ctx := context.Background()

	const (
		writes  = 50
		readers = 4
		amount  = 100
	)
	report := func() int64 {
		r, err := svc.GetReportSummary(ctx, 1, "2025-09-01", "2025-09-30")
		if err != nil {
			t.Errorf("report: %v", err)
		}
		return r.Total
	}

	var written atomic.Int64
	done := make(chan struct{})
	var wg sync.WaitGroup
	for range readers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				select {
				case <-done:
					return
				default:
				}
				want := written.Load() * amount
				if got := report(); got < want {
					t.Errorf("stale report: total %d, at least %d was written before the request", got, want)
					return
				}
			}
		}()
	}

	for i := 1; i <= writes; i++ {
		tx := domain.Transaction{UserID: 1, Amount: amount, Category: "food", Date: "2025-09-10"}
		if err := svc.AddTransaction(ctx, &tx); err != nil {
			t.Fatalf("write %d: %v", i, err)
		}
		written.Add(1)
		if got, want := report(), int64(i*amount); got != want {
			t.Fatalf("report after write %d is stale: total %d, want %d", i, got, want)
		}
	}
	close(done)
	wg.Wait()

	if got, want := report(), int64(writes*amount); got != want {
		t.Errorf("final report is stale: total %d, want %d", got, want)
	}
}
