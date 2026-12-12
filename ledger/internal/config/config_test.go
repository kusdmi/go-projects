package config

import (
	"os"
	"testing"
	"time"
)

func TestLoadCacheTTL(t *testing.T) {
	tests := []struct {
		name       string
		reportTTL  string
		budgetsTTL string
		wantReport time.Duration
		wantBudget time.Duration
		wantErr    bool
	}{
		{"defaults", "", "", 30 * time.Second, 30 * time.Second, false},
		{"custom", "1m", "10s", time.Minute, 10 * time.Second, false},
		{"invalid", "soon", "", 0, 0, true},
		{"zero means forever in redis", "", "0s", 0, 0, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("POSTGRES_DSN", "postgres://test")
			setOrUnset(t, "REPORT_CACHE_TTL", tt.reportTTL)
			setOrUnset(t, "BUDGETS_CACHE_TTL", tt.budgetsTTL)

			cfg, err := Load()
			if (err != nil) != tt.wantErr {
				t.Fatalf("Load() error = %v, wantErr %v", err, tt.wantErr)
			}
			if cfg.ReportCacheTTL != tt.wantReport || cfg.BudgetsCacheTTL != tt.wantBudget {
				t.Errorf("got report ttl %v, budgets ttl %v", cfg.ReportCacheTTL, cfg.BudgetsCacheTTL)
			}
		})
	}
}

// setOrUnset задаёт переменную на время теста, пустое значение — переменной нет.
// t.Setenv вызывается в обоих случаях, чтобы после теста вернулось исходное значение.
func setOrUnset(t *testing.T, key, value string) {
	t.Setenv(key, value)
	if value == "" {
		os.Unsetenv(key)
	}
}
