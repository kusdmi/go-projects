package ledger

import "example.com/finance/ledger/internal/domain"

type (
	Budget      = domain.Budget
	Transaction = domain.Transaction
)

var (
	ErrBudgetNotFound = domain.ErrBudgetNotFound
	ErrBudgetExceeded = domain.ErrBudgetExceeded
	ErrInvalidAmount  = domain.ErrInvalidAmount
)

// ParseAmount переводит сумму вида "1250.50" в копейки.
func ParseAmount(s string) (int64, error) { return domain.ParseAmount(s) }

// FormatAmount переводит копейки в строку вида "1250.50".
func FormatAmount(amount int64) string { return domain.FormatAmount(amount) }
