package usecase

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"sort"

	"example.com/finance/ledger/internal/domain"
)

// ImportTransactions сохраняет транзакции из CSV в формате экспорта. Каждая строка сохраняется
// отдельно с той же проверкой бюджета, что и AddTransaction, поэтому строки файла учитываются
// в тратах месяца для следующих строк. Невалидные строки и строки сверх бюджета попадают
// в ImportResult.Errors, остальные сохраняются.
//
// Ошибка возвращается, если файл не разобрать целиком или сохранение упало не по вине строки
// (например, недоступна БД). В последнем случае строки до упавшей уже сохранены.
func (s *Service) ImportTransactions(ctx context.Context, userID int64, data []byte) (domain.ImportResult, error) {
	if userID <= 0 {
		return domain.ImportResult{}, domain.ErrUserRequired
	}
	rows, rowErrs, err := domain.ParseTransactionsCSV(bytes.NewReader(data), userID)
	if err != nil {
		return domain.ImportResult{}, err
	}

	res := domain.ImportResult{Total: len(rows) + len(rowErrs), Errors: rowErrs}
	defer func() {
		if res.Imported > 0 {
			// Кеш сбрасываем, даже если клиент уже отключился: сохранённые строки остаются в БД.
			s.invalidateReports(context.WithoutCancel(ctx), userID)
		}
	}()

	for _, row := range rows {
		tx := row.Transaction
		err := s.saveTransaction(ctx, &tx)
		var ve *domain.ValidationError
		switch {
		case err == nil:
			res.Imported++
		case errors.Is(err, domain.ErrBudgetExceeded), errors.As(err, &ve):
			res.Errors = append(res.Errors, domain.ImportError{Line: row.Line, Message: err.Error()})
		default:
			return domain.ImportResult{}, fmt.Errorf("import transactions: line %d: %w", row.Line, err)
		}
	}

	sort.Slice(res.Errors, func(i, j int) bool {
		return res.Errors[i].Line < res.Errors[j].Line
	})
	return res, nil
}
