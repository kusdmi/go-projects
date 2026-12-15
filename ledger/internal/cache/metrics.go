package cache

import "github.com/prometheus/client_golang/prometheus"

// Metrics — счётчики обращений к кешу. Метка cache — имя кеша (report, budgets).
type Metrics struct {
	hits    *prometheus.CounterVec
	misses  *prometheus.CounterVec
	skipped *prometheus.CounterVec
	errors  *prometheus.CounterVec
}

// NewMetrics создаёт счётчики и регистрирует их в reg.
func NewMetrics(reg prometheus.Registerer) *Metrics {
	m := &Metrics{
		hits: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "ledger_cache_hits_total",
			Help: "Values found in Redis.",
		}, []string{"cache"}),
		misses: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "ledger_cache_misses_total",
			Help: "Values not found in Redis, built from the database and set.",
		}, []string{"cache"}),
		skipped: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "ledger_cache_skipped_total",
			Help: "Lookups that did not go to Redis because it failed recently.",
		}, []string{"cache"}),
		errors: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "ledger_cache_errors_total",
			Help: "Failed cache operations: get or set in Redis, version read from the database.",
		}, []string{"cache", "op"}),
	}
	reg.MustRegister(m.hits, m.misses, m.skipped, m.errors)
	return m
}

// init создаёт счётчики кеша name заранее, чтобы в /metrics были и нулевые значения.
func (m *Metrics) init(name string) {
	m.hits.WithLabelValues(name)
	m.misses.WithLabelValues(name)
	m.skipped.WithLabelValues(name)
	for _, op := range []string{"get", "set", "version"} {
		m.errors.WithLabelValues(name, op)
	}
}
