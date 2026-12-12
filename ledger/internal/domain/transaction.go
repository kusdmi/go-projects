package domain

import (
	"errors"
	"strings"
	"time"
)

// Transaction — трата пользователя. Amount хранится в копейках, Date — в формате YYYY-MM-DD.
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
	if strings.TrimSpace(t.Category) == "" {
		return errors.New("transaction category cannot be empty")
	}
	if _, err := time.Parse(time.DateOnly, t.Date); err != nil {
		return errors.New("transaction date must be in YYYY-MM-DD format")
	}
	return nil
}
