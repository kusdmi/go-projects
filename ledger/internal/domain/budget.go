package domain

import (
	"errors"
	"fmt"
	"strings"
)

// Budget — месячный лимит трат по категории. Limit хранится в копейках.
type Budget struct {
	UserID   int64
	Category string
	Limit    int64
}

func (b Budget) Validate() error {
	if b.UserID <= 0 {
		return ErrUserRequired
	}
	if strings.TrimSpace(b.Category) == "" {
		return errors.New("budget category cannot be empty")
	}
	if b.Limit <= 0 {
		return fmt.Errorf("budget limit must be positive, got %s", FormatAmount(b.Limit))
	}
	if b.Limit > MaxAmount {
		return errors.New("budget limit is too large")
	}
	return nil
}

var (
	ErrUserRequired   = errors.New("user id is required")
	ErrBudgetNotFound = errors.New("budget not found")
	ErrBudgetExceeded = errors.New("budget exceeded")
)
