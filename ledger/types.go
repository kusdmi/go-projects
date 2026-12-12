package ledger

import "example.com/finance/ledger/internal/domain"

type (
	Budget      = domain.Budget
	Transaction = domain.Transaction
)

var (
	ErrBudgetNotFound = domain.ErrBudgetNotFound
	ErrBudgetExceeded = domain.ErrBudgetExceeded
)
