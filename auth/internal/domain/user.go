package domain

import (
	"net/mail"
	"strings"
	"time"
)

const (
	maxEmailLength    = 254
	minPasswordLength = 8
	// bcrypt учитывает только первые 72 байта пароля, более длинный отклоняем.
	maxPasswordBytes = 72
)

type User struct {
	ID           int64
	Email        string
	PasswordHash string
	CreatedAt    time.Time
}

// NormalizeEmail убирает пробелы по краям и приводит адрес к нижнему регистру,
// чтобы User@Mail.ru и user@mail.ru были одним пользователем.
func NormalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

// ValidateEmail проверяет уже нормализованный адрес.
func ValidateEmail(email string) error {
	if email == "" {
		return invalid("email is required")
	}
	if len(email) > maxEmailLength {
		return invalid("email is too long")
	}
	addr, err := mail.ParseAddress(email)
	if err != nil || addr.Address != email {
		return invalid("email is invalid")
	}
	return nil
}

func ValidatePassword(password string) error {
	if len([]rune(password)) < minPasswordLength {
		return invalid("password must be at least %d characters", minPasswordLength)
	}
	if len(password) > maxPasswordBytes {
		return invalid("password must be at most %d bytes", maxPasswordBytes)
	}
	return nil
}
