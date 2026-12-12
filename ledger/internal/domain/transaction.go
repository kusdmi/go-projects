package domain

import (
	"errors"
	"time"
)

// Transaction — трата пользователя. Amount хранится в копейках.
type Transaction struct {
	ID          int64
	UserID      int64
	Amount      int64
	Category    string
	Description string
	Date        string
	CreatedAt   time.Time
}

func (t Transaction) Validate() error {
	if t.UserID <= 0 {
		return ErrUserRequired
	}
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
