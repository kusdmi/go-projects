package domain

import (
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"strings"
)

// CSVHeader — колонки CSV-файла транзакций. Один формат у экспорта и импорта.
var CSVHeader = []string{"date", "amount", "category", "description"}

// MaxImportRows ограничивает число строк в одном импорте: строки сохраняются по одной,
// и большой файл не уложится во время ожидания ответа Gateway.
const MaxImportRows = 1000

// ImportRow — разобранная строка CSV. Line — номер строки в файле, заголовок — строка 1.
type ImportRow struct {
	Line        int
	Transaction Transaction
}

// ImportError — строка CSV, которая не сохранена, и причина.
type ImportError struct {
	Line    int
	Message string
}

// ImportResult — итог импорта: сколько строк с данными в файле, сколько сохранено и ошибки по строкам.
type ImportResult struct {
	Total    int
	Imported int
	Errors   []ImportError
}

func (r ImportResult) Failed() int {
	return len(r.Errors)
}

// ParseTransactionsCSV разбирает CSV с заголовком date,amount,category,description.
// Невалидные строки не прерывают разбор и возвращаются в []ImportError.
// Ошибка возвращается, если файл целиком не подходит: пустой, без заголовка, сломанный CSV
// или слишком много строк.
func ParseTransactionsCSV(r io.Reader, userID int64) ([]ImportRow, []ImportError, error) {
	cr := csv.NewReader(r)
	cr.FieldsPerRecord = -1

	header, err := cr.Read()
	if errors.Is(err, io.EOF) {
		return nil, nil, invalid("csv file is empty")
	}
	if err != nil {
		return nil, nil, csvError(err)
	}
	if !isCSVHeader(header) {
		return nil, nil, invalid("csv header must be %s", strings.Join(CSVHeader, ","))
	}

	var (
		rows    []ImportRow
		rowErrs []ImportError
	)
	for {
		record, err := cr.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, nil, csvError(err)
		}
		if len(rows)+len(rowErrs) == MaxImportRows {
			return nil, nil, invalid("csv file has too many rows, at most %d allowed", MaxImportRows)
		}

		line, _ := cr.FieldPos(0)
		tx, err := parseCSVRecord(record, userID)
		if err != nil {
			rowErrs = append(rowErrs, ImportError{Line: line, Message: err.Error()})
			continue
		}
		rows = append(rows, ImportRow{Line: line, Transaction: tx})
	}
	return rows, rowErrs, nil
}

func parseCSVRecord(record []string, userID int64) (Transaction, error) {
	if len(record) != len(CSVHeader) {
		return Transaction{}, fmt.Errorf("expected %d columns, got %d", len(CSVHeader), len(record))
	}
	amount, err := ParseAmount(record[1])
	if err != nil {
		return Transaction{}, err
	}
	tx := Transaction{
		UserID:      userID,
		Date:        strings.TrimSpace(record[0]),
		Amount:      amount,
		Category:    NormalizeCategory(record[2]),
		Description: strings.TrimSpace(record[3]),
	}
	if err := tx.Validate(); err != nil {
		return Transaction{}, err
	}
	return tx, nil
}

// isCSVHeader сравнивает заголовок без учёта регистра и пробелов. BOM в начале добавляют
// Excel и Google Таблицы при выгрузке в CSV.
func isCSVHeader(header []string) bool {
	if len(header) != len(CSVHeader) {
		return false
	}
	header[0] = strings.TrimPrefix(header[0], "\ufeff")
	for i, name := range header {
		if strings.ToLower(strings.TrimSpace(name)) != CSVHeader[i] {
			return false
		}
	}
	return true
}

func csvError(err error) error {
	var pe *csv.ParseError
	if errors.As(err, &pe) {
		return invalid("invalid csv at line %d: %v", pe.Line, pe.Err)
	}
	return fmt.Errorf("read csv: %w", err)
}
