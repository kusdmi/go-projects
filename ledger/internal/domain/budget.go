package domain

import (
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
		return invalid("budget category cannot be empty")
	}
	if b.Limit <= 0 {
		return invalid("budget limit must be positive, got %s", FormatAmount(b.Limit))
	}
	if b.Limit > MaxAmount {
		return invalid("budget limit is too large")
	}
	return nil
}

// CheckSpending возвращает ErrBudgetExceeded, если траты за месяц вместе с новой суммой превысят лимит.
func (b Budget) CheckSpending(monthSpent, amount int64) error {
	if monthSpent+amount > b.Limit {
		return fmt.Errorf("%w for category %q: limit=%s, would be=%s",
			ErrBudgetExceeded, b.Category, FormatAmount(b.Limit), FormatAmount(monthSpent+amount))
	}
	return nil
}
