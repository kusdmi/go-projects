package cache

import "github.com/prometheus/client_golang/prometheus"

// Metrics — счётчики обращений к кешу. Метка cache — имя кеша (reports, budgets).
type Metrics struct {
	lookups *prometheus.CounterVec
	errors  *prometheus.CounterVec
}

// NewMetrics создаёт счётчики и регистрирует их в reg.
func NewMetrics(reg prometheus.Registerer) *Metrics {
	m := &Metrics{
		lookups: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "ledger_cache_lookups_total",
			Help: "Cache lookups by result: hit, miss or skipped (Redis is paused after an error).",
		}, []string{"cache", "result"}),
		errors: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "ledger_cache_errors_total",
			Help: "Failed cache operations by operation: get or set.",
		}, []string{"cache", "op"}),
	}
	reg.MustRegister(m.lookups, m.errors)
	return m
}
