package domain

import "time"

// TransactionFilter — необязательные условия выборки транзакций. Пустое поле — без ограничения.
// From и To входят в период.
type TransactionFilter struct {
	From     string
	To       string
	Category string
}

// Validate проверяет формат заданных дат и что from не позже to, если заданы обе.
func (f TransactionFilter) Validate() error {
	var start, end time.Time
	var err error
	if f.From != "" {
		if start, err = time.Parse(time.DateOnly, f.From); err != nil {
			return invalid("from must be in YYYY-MM-DD format")
		}
	}
	if f.To != "" {
		if end, err = time.Parse(time.DateOnly, f.To); err != nil {
			return invalid("to must be in YYYY-MM-DD format")
		}
	}
	if f.From != "" && f.To != "" && start.After(end) {
		return invalid("from must not be after to")
	}
	return nil
}
