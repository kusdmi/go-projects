package usecase

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"

	"example.com/finance/ledger/internal/domain"
)

// GetReportSummary возвращает отчёт пользователя за период: траты по категориям,
// лимит и процент для категорий с бюджетом, общий итог. Результат кешируется.
func (s *Service) GetReportSummary(ctx context.Context, userID int64, from, to string) (domain.Report, error) {
	if userID <= 0 {
		return domain.Report{}, domain.ErrUserRequired
	}
	if err := domain.ValidatePeriod(from, to); err != nil {
		return domain.Report{}, err
	}

	key := fmt.Sprintf("report:summary:%d:%s:%s", userID, from, to)
	if report, ok := s.cachedReport(ctx, key); ok {
		return report, nil
	}

	spent, err := s.transactions.SummaryByCategory(ctx, userID, from, to)
	if err != nil {
		return domain.Report{}, fmt.Errorf("report summary: %w", err)
	}
	budgets, err := s.budgets.List(ctx, userID)
	if err != nil {
		return domain.Report{}, fmt.Errorf("report summary: %w", err)
	}
	report := domain.BuildReport(from, to, spent, budgets)

	s.cacheReport(ctx, key, report)
	return report, nil
}

func (s *Service) cachedReport(ctx context.Context, key string) (domain.Report, bool) {
	if s.caches.Reports == nil {
		return domain.Report{}, false
	}
	data, ok, err := s.caches.Reports.Get(ctx, key)
	if err != nil {
		slog.Warn("cache get failed", "key", key, "err", err)
		return domain.Report{}, false
	}
	if !ok {
		slog.Info("cache miss", "key", key)
		return domain.Report{}, false
	}

	// Months == 0 — значение, записанное прошлой версией сервиса, его пересчитываем.
	var report domain.Report
	if err := json.Unmarshal(data, &report); err != nil || report.Months == 0 {
		slog.Warn("cache value is broken", "key", key, "err", err)
		return domain.Report{}, false
	}
	slog.Info("cache hit", "key", key)
	return report, true
}

func (s *Service) cacheReport(ctx context.Context, key string, report domain.Report) {
	if s.caches.Reports == nil {
		return
	}
	data, err := json.Marshal(report)
	if err != nil {
		slog.Warn("marshal report for cache", "key", key, "err", err)
		return
	}
	if err := s.caches.Reports.Set(ctx, key, data, s.caches.ReportTTL); err != nil {
		slog.Warn("cache set failed", "key", key, "err", err)
		return
	}
	slog.Info("cache set", "key", key, "ttl", s.caches.ReportTTL.String())
}
