package usecase

import (
	"context"
	"fmt"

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
	var cached domain.Report
	if readCache(ctx, s.caches.Reports, key, &cached) {
		return cached, nil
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

	writeCache(ctx, s.caches.Reports, key, report, s.caches.ReportTTL)
	return report, nil
}
