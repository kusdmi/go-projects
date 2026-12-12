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
	ErrEmailTaken   = errors.New("email is already registered")
	ErrUserNotFound = errors.New("user not found")
	// ErrInvalidCredentials не уточняет, что именно не так: email или пароль,
	// чтобы по ответу нельзя было проверить, зарегистрирован ли адрес.
	ErrInvalidCredentials = errors.New("invalid email or password")
)
