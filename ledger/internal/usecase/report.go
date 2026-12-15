package usecase

import (
	"context"
	"fmt"

	"example.com/finance/ledger/internal/domain"
)

// GetReportSummary возвращает отчёт пользователя за период: траты по категориям,
// лимит и процент для категорий с бюджетом, общий итог. Результат кешируется.
//
// Сначала читается версия данных пользователя: если с прошлого отчёта траты или бюджеты
// менялись, версия уже другая и в кеш никто не попадёт. При промахе версия, траты и бюджеты
// читаются одним снимком БД, и отчёт пишется в кеш под версией этого снимка. Так даже отчёт,
// посчитанный параллельно с записью, не окажется в кеше под новой версией.
func (s *Service) GetReportSummary(ctx context.Context, userID int64, from, to string) (domain.Report, error) {
	if userID <= 0 {
		return domain.Report{}, domain.ErrUserRequired
	}
	if err := domain.ValidatePeriod(from, to); err != nil {
		return domain.Report{}, err
	}

	cache := s.caches.Reports
	if cache != nil {
		version, err := s.snapshots.Version(ctx, userID)
		if err != nil {
			return domain.Report{}, fmt.Errorf("report summary: %w", err)
		}
		var cached domain.Report
		if readCache(ctx, cache, reportKey(userID, version, from, to), &cached) {
			return cached, nil
		}
	}

	data, err := s.snapshots.ReportData(ctx, userID, from, to)
	if err != nil {
		return domain.Report{}, fmt.Errorf("report summary: %w", err)
	}
	report := domain.BuildReport(from, to, data.Spent, data.Budgets)

	if cache != nil {
		writeCache(ctx, cache, reportKey(userID, data.Version, from, to), report, s.caches.ReportTTL)
	}
	return report, nil
}

func reportKey(userID, version int64, from, to string) string {
	return fmt.Sprintf("report:summary:%d:v%d:%s:%s", userID, version, from, to)
}
