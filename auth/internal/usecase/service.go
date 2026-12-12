package usecase

import (
	"context"

	"example.com/finance/auth/internal/domain"
)

type UserRepository interface {
	// Create сохраняет пользователя и заполняет ID и CreatedAt.
	// Если email уже занят, возвращает domain.ErrEmailTaken.
	Create(ctx context.Context, u *domain.User) error
	// GetByEmail возвращает domain.ErrUserNotFound, если пользователя нет.
	GetByEmail(ctx context.Context, email string) (domain.User, error)
}

type TokenIssuer interface {
	Issue(userID int64) (string, error)
}

type Service struct {
	users    UserRepository
	tokens   TokenIssuer
	hashCost int
}

// New создаёт сервис. hashCost — стоимость bcrypt (bcrypt.DefaultCost в сервисе,
// bcrypt.MinCost в тестах, чтобы они не тормозили).
func New(users UserRepository, tokens TokenIssuer, hashCost int) *Service {
	return &Service{users: users, tokens: tokens, hashCost: hashCost}
}
