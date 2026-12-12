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
		slog.Info("cache hit", "key", key)
		return report, nil
	}
	slog.Info("cache miss", "key", key)

	spent, err := s.transactions.SummaryByCategory(ctx, userID, from, to)
	if err != nil {
		return domain.Report{}, fmt.Errorf("report summary: %w", err)
	}
	budgets, err := s.budgets.List(ctx, userID)
	if err != nil {
		return domain.Report{}, fmt.Errorf("report summary: %w", err)
	}
	report := domain.BuildReport(from, to, spent, budgets)

	data, err := json.Marshal(report)
	if err != nil {
		return domain.Report{}, fmt.Errorf("marshal report summary: %w", err)
	}
	if err := s.reportCache.Set(ctx, key, data, s.reportTTL); err != nil {
		slog.Warn("cache set failed", "key", key, "err", err)
	} else {
		slog.Info("cache set", "key", key, "ttl", s.reportTTL.String())
	}

	return report, nil
}

func (s *Service) cachedReport(ctx context.Context, key string) (domain.Report, bool) {
	data, ok, err := s.reportCache.Get(ctx, key)
	if err != nil {
		slog.Warn("cache get failed", "key", key, "err", err)
		return domain.Report{}, false
	}
	if !ok {
		return domain.Report{}, false
	}

	// Пустой From — значение в старом формате (до отчёта с бюджетами), его пересчитываем.
	var report domain.Report
	if err := json.Unmarshal(data, &report); err != nil || report.From == "" {
		slog.Warn("cache value is broken", "key", key, "err", err)
		return domain.Report{}, false
	}
	return report, true
}
