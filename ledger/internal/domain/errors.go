package domain

import (
	"errors"
	"fmt"
)

// ValidationError — ошибка во входных данных. Её текст можно показать клиенту.
type ValidationError struct {
	Message string
}

func (e *ValidationError) Error() string {
	return e.Message
}

func invalid(format string, args ...any) error {
	return &ValidationError{Message: fmt.Sprintf(format, args...)}
}

var (
	ErrUserRequired   = invalid("user id is required")
	ErrBudgetNotFound = errors.New("budget not found")
	ErrBudgetExceeded = errors.New("budget exceeded")
)
