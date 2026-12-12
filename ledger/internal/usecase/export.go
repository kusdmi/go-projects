package usecase

import (
	"bytes"
	"context"
	"encoding/csv"
	"fmt"

	"example.com/finance/ledger/internal/domain"
)

// csvHeader — колонки CSV. Тот же формат принимает импорт.
var csvHeader = []string{"date", "amount", "category", "description"}

// ExportTransactions возвращает транзакции пользователя за период в CSV с заголовком.
// Суммы записываются в виде 1250.50, транзакции идут в порядке дат.
func (s *Service) ExportTransactions(ctx context.Context, userID int64, from, to string) ([]byte, error) {
	if userID <= 0 {
		return nil, domain.ErrUserRequired
	}
	if err := domain.ValidatePeriod(from, to); err != nil {
		return nil, err
	}

	txs, err := s.transactions.ListByPeriod(ctx, userID, from, to)
	if err != nil {
		return nil, fmt.Errorf("export transactions: %w", err)
	}

	var buf bytes.Buffer
	w := csv.NewWriter(&buf)
	if err := w.Write(csvHeader); err != nil {
		return nil, fmt.Errorf("write csv: %w", err)
	}
	for _, tx := range txs {
		if err := w.Write([]string{tx.Date, domain.FormatAmount(tx.Amount), tx.Category, tx.Description}); err != nil {
			return nil, fmt.Errorf("write csv: %w", err)
		}
	}
	w.Flush()
	if err := w.Error(); err != nil {
		return nil, fmt.Errorf("write csv: %w", err)
	}
	return buf.Bytes(), nil
}
