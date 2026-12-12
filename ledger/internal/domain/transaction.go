package domain

import "errors"

// Transaction — трата пользователя. Amount хранится в копейках.
type Transaction struct {
	ID          int64
	Amount      int64
	Category    string
	Description string
	Date        string
}

func (t Transaction) Validate() error {
	if t.Amount <= 0 {
		return errors.New("transaction amount must be positive")
	}
	if t.Amount > MaxAmount {
		return errors.New("transaction amount is too large")
	}
	if t.Category == "" {
		return errors.New("transaction category cannot be empty")
	}
	return nil
}
