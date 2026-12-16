package usecase

import (
	"bytes"
	"context"
	"fmt"
	"sort"

	"example.com/finance/ledger/internal/domain"
)

// ImportTransactions сохраняет транзакции из CSV в формате экспорта одной транзакцией БД.
// Бюджет проверяется для каждой строки так же, как в AddTransaction, и строки файла учитываются
// в тратах месяца для следующих строк. Невалидные строки и строки сверх бюджета попадают
// в ImportResult.Errors, остальные сохраняются.
//
// Ошибка возвращается, если файл не разобрать целиком или сохранение упало не по вине строки
// (например, недоступна БД). В последнем случае не сохраняется ни одна строка.
func (s *Service) ImportTransactions(ctx context.Context, userID int64, data []byte) (domain.ImportResult, error) {
	if userID <= 0 {
		return domain.ImportResult{}, domain.ErrUserRequired
	}
	rows, rowErrs, err := domain.ParseTransactionsCSV(bytes.NewReader(data), userID)
	if err != nil {
		return domain.ImportResult{}, err
	}

	txs := make([]domain.Transaction, len(rows))
	for i, row := range rows {
		txs[i] = row.Transaction
	}
	check := func(tx domain.Transaction, b domain.Budget, monthSpent int64) error {
		return b.CheckSpending(monthSpent, tx.Amount)
	}
	rejected, err := s.transactions.AddBatch(ctx, userID, txs, check)
	if err != nil {
		return domain.ImportResult{}, fmt.Errorf("import transactions: %w", err)
	}

	res := domain.ImportResult{Total: len(rows) + len(rowErrs), Errors: rowErrs}
	for i, err := range rejected {
		if err != nil {
			res.Errors = append(res.Errors, domain.ImportError{Line: rows[i].Line, Message: err.Error()})
			continue
		}
		res.Imported++
	}

	sort.Slice(res.Errors, func(i, j int) bool {
		return res.Errors[i].Line < res.Errors[j].Line
	})
	return res, nil
}
