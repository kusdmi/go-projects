package usecase

import (
	"context"
	"errors"
	"strconv"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"

	"example.com/finance/auth/internal/domain"
)

type fakeUsers struct {
	byEmail map[string]domain.User
	err     error
}

func newFakeUsers() *fakeUsers {
	return &fakeUsers{byEmail: map[string]domain.User{}}
}

func (f *fakeUsers) Create(_ context.Context, u *domain.User) error {
	if f.err != nil {
		return f.err
	}
	if _, ok := f.byEmail[u.Email]; ok {
		return domain.ErrEmailTaken
	}
	u.ID = int64(len(f.byEmail) + 1)
	u.CreatedAt = time.Date(2025, 9, 10, 12, 0, 0, 0, time.UTC)
	f.byEmail[u.Email] = *u
	return nil
}

func (f *fakeUsers) GetByEmail(_ context.Context, email string) (domain.User, error) {
	if f.err != nil {
		return domain.User{}, f.err
	}
	u, ok := f.byEmail[email]
	if !ok {
		return domain.User{}, domain.ErrUserNotFound
	}
	return u, nil
}

type fakeTokens struct {
	err error
}

func (f fakeTokens) Issue(userID int64) (string, error) {
	if f.err != nil {
		return "", f.err
	}
	return "token-" + strconv.FormatInt(userID, 10), nil
}

func newTestService(users *fakeUsers) *Service {
	return New(users, fakeTokens{}, bcrypt.MinCost)
}

func TestRegister(t *testing.T) {
	users := newFakeUsers()
	svc := newTestService(users)

	u, err := svc.Register(context.Background(), "  User@Mail.ru ", "secret123")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if u.ID != 1 || u.Email != "user@mail.ru" || u.CreatedAt.IsZero() {
		t.Errorf("unexpected user: %+v", u)
	}

	stored := users.byEmail["user@mail.ru"]
	if stored.PasswordHash == "secret123" {
		t.Fatal("password must not be stored in plain text")
	}
	if err := bcrypt.CompareHashAndPassword([]byte(stored.PasswordHash), []byte("secret123")); err != nil {
		t.Errorf("stored hash does not match password: %v", err)
	}
}

func TestRegisterErrors(t *testing.T) {
	tests := []struct {
		name      string
		email     string
		password  string
		repoErr   error
		wantValid bool
		wantErr   error
	}{
		{name: "invalid email", email: "user", password: "secret123", wantValid: true},
		{name: "short password", email: "user@mail.ru", password: "123", wantValid: true},
		{name: "email taken", email: "taken@mail.ru", password: "secret123", wantErr: domain.ErrEmailTaken},
		{name: "email taken in other case", email: "TAKEN@mail.ru", password: "secret123", wantErr: domain.ErrEmailTaken},
		{name: "repository failure", email: "new@mail.ru", password: "secret123", repoErr: errors.New("db is down")},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			users := newFakeUsers()
			svc := newTestService(users)
			if _, err := svc.Register(context.Background(), "taken@mail.ru", "secret123"); err != nil {
				t.Fatalf("register first user: %v", err)
			}
			users.err = tt.repoErr

			_, err := svc.Register(context.Background(), tt.email, tt.password)
			if err == nil {
				t.Fatal("expected error")
			}
			var ve *domain.ValidationError
			if tt.wantValid != errors.As(err, &ve) {
				t.Errorf("expected validation error = %v, got %v", tt.wantValid, err)
			}
			if tt.wantErr != nil && !errors.Is(err, tt.wantErr) {
				t.Errorf("expected %v, got %v", tt.wantErr, err)
			}
		})
	}
}

func TestLogin(t *testing.T) {
	tests := []struct {
		name      string
		email     string
		password  string
		tokens    fakeTokens
		wantToken string
		wantErr   error
	}{
		{name: "valid", email: "user@mail.ru", password: "secret123", wantToken: "token-1"},
		{name: "email in other case", email: " USER@mail.ru", password: "secret123", wantToken: "token-1"},
		{name: "wrong password", email: "user@mail.ru", password: "wrong-password", wantErr: domain.ErrInvalidCredentials},
		{name: "unknown email", email: "nobody@mail.ru", password: "secret123", wantErr: domain.ErrInvalidCredentials},
		{name: "issuer failure", email: "user@mail.ru", password: "secret123", tokens: fakeTokens{err: errors.New("boom")}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			users := newFakeUsers()
			svc := New(users, tt.tokens, bcrypt.MinCost)
			if _, err := svc.Register(context.Background(), "user@mail.ru", "secret123"); err != nil {
				t.Fatalf("register: %v", err)
			}

			token, err := svc.Login(context.Background(), tt.email, tt.password)
			if tt.wantToken != "" {
				if err != nil || token != tt.wantToken {
					t.Fatalf("expected token %q, got %q, err %v", tt.wantToken, token, err)
				}
				return
			}
			if err == nil {
				t.Fatalf("expected error, got token %q", token)
			}
			if tt.wantErr != nil && !errors.Is(err, tt.wantErr) {
				t.Errorf("expected %v, got %v", tt.wantErr, err)
			}
			if tt.wantErr == nil && errors.Is(err, domain.ErrInvalidCredentials) {
				t.Errorf("internal failure must not look like bad credentials: %v", err)
			}
		})
	}
}
