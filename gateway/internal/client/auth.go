package client

import (
	"context"
	"fmt"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	authv1 "example.com/finance/api/gen/auth/v1"
)

type User struct {
	ID        int64
	Email     string
	CreatedAt time.Time
}

// Auth вызывает AuthService. Ошибки, как и у Ledger, возвращаются без обёртки.
type Auth struct {
	conn *grpc.ClientConn
	api  authv1.AuthServiceClient
}

// NewAuth создаёт клиент с ленивым подключением, timeout ограничивает каждый вызов.
func NewAuth(addr string, timeout time.Duration) (*Auth, error) {
	conn, err := grpc.NewClient(addr,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithUnaryInterceptor(timeoutInterceptor(timeout)),
	)
	if err != nil {
		return nil, fmt.Errorf("create auth client: %w", err)
	}
	return &Auth{conn: conn, api: authv1.NewAuthServiceClient(conn)}, nil
}

func (a *Auth) Close() error {
	return a.conn.Close()
}

func (a *Auth) Register(ctx context.Context, email, password string) (User, error) {
	resp, err := a.api.Register(ctx, &authv1.RegisterRequest{Email: email, Password: password})
	if err != nil {
		return User{}, err
	}
	u := resp.GetUser()
	return User{ID: u.GetId(), Email: u.GetEmail(), CreatedAt: u.GetCreatedAt().AsTime()}, nil
}

// Login возвращает подписанный JWT.
func (a *Auth) Login(ctx context.Context, email, password string) (string, error) {
	resp, err := a.api.Login(ctx, &authv1.LoginRequest{Email: email, Password: password})
	if err != nil {
		return "", err
	}
	return resp.GetToken(), nil
}
