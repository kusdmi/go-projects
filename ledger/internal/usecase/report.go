package usecase

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"

	"example.com/finance/ledger/internal/domain"
)

// GetReportSummary возвращает траты пользователя по категориям за период в копейках, результат кешируется.
func (s *Service) GetReportSummary(ctx context.Context, userID int64, from, to string) (map[string]int64, error) {
	if userID <= 0 {
		return nil, domain.ErrUserRequired
	}
	key := fmt.Sprintf("report:summary:%d:%s:%s", userID, from, to)

	if summary, ok := s.cachedSummary(ctx, key); ok {
		slog.Info("cache hit", "key", key)
		return summary, nil
	}
	slog.Info("cache miss", "key", key)

	summary, err := s.transactions.SummaryByCategory(ctx, userID, from, to)
	if err != nil {
		return nil, fmt.Errorf("report summary: %w", err)
	}

	data, err := json.Marshal(summary)
	if err != nil {
		return nil, fmt.Errorf("marshal report summary: %w", err)
	}
	if err := s.reportCache.Set(ctx, key, data, s.reportTTL); err != nil {
		slog.Warn("cache set failed", "key", key, "err", err)
	} else {
		slog.Info("cache set", "key", key, "ttl", s.reportTTL.String())
	}

	return summary, nil
}

func (s *Service) cachedSummary(ctx context.Context, key string) (map[string]int64, bool) {
	data, ok, err := s.reportCache.Get(ctx, key)
	if err != nil {
		slog.Warn("cache get failed", "key", key, "err", err)
		return nil, false
	}
	if !ok {
		return nil, false
	}

	var summary map[string]int64
	if err := json.Unmarshal(data, &summary); err != nil {
		slog.Warn("cache value is broken", "key", key, "err", err)
		return nil, false
	}
	return summary, true
}
