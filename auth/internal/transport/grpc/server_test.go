package grpc

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	authv1 "example.com/finance/api/gen/auth/v1"
	"example.com/finance/auth/internal/domain"
)

type fakeAuth struct {
	err error
}

func (f fakeAuth) Register(_ context.Context, email, _ string) (domain.User, error) {
	if f.err != nil {
		return domain.User{}, f.err
	}
	return domain.User{ID: 3, Email: email, CreatedAt: time.Date(2025, 9, 10, 12, 0, 0, 0, time.UTC)}, nil
}

func (f fakeAuth) Login(context.Context, string, string) (string, error) {
	if f.err != nil {
		return "", f.err
	}
	return "signed-token", nil
}

func TestRegister(t *testing.T) {
	h := NewHandler(fakeAuth{})

	resp, err := h.Register(context.Background(), &authv1.RegisterRequest{Email: "user@mail.ru", Password: "secret123"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	u := resp.GetUser()
	if u.GetId() != 3 || u.GetEmail() != "user@mail.ru" || u.GetCreatedAt().AsTime().IsZero() {
		t.Errorf("unexpected user: %v", u)
	}
}

func TestLogin(t *testing.T) {
	resp, err := NewHandler(fakeAuth{}).Login(context.Background(), &authv1.LoginRequest{Email: "user@mail.ru", Password: "secret123"})
	if err != nil || resp.GetToken() != "signed-token" {
		t.Errorf("expected token, got %v, err %v", resp, err)
	}
}

func TestErrorCodes(t *testing.T) {
	tests := []struct {
		name    string
		err     error
		code    codes.Code
		message string
	}{
		{"validation", &domain.ValidationError{Message: "email is invalid"}, codes.InvalidArgument, "email is invalid"},
		{"email taken", fmt.Errorf("create user: %w", domain.ErrEmailTaken), codes.AlreadyExists, "email is already registered"},
		{"bad credentials", domain.ErrInvalidCredentials, codes.Unauthenticated, "invalid email or password"},
		{"deadline", context.DeadlineExceeded, codes.DeadlineExceeded, "request timed out"},
		{"internal is hidden", errors.New("pq: connection refused"), codes.Internal, "internal error"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := NewHandler(fakeAuth{err: tt.err})
			_, err := h.Register(context.Background(), &authv1.RegisterRequest{})
			st := status.Convert(err)
			if st.Code() != tt.code || st.Message() != tt.message {
				t.Errorf("expected %v %q, got %v %q", tt.code, tt.message, st.Code(), st.Message())
			}
		})
	}
}
