package postgres

import (
	"context"
	"database/sql"
	"errors"
	"net/url"
	"os"
	"strings"
	"testing"

	"example.com/finance/auth/internal/domain"
)

// openTestDB подключается к базе из TEST_POSTGRES_DSN, применяет миграции и очищает users.
// Без переменной тест пропускается, а база без суффикса _test не принимается,
// чтобы случайно не очистить рабочую базу.
func openTestDB(t *testing.T) *sql.DB {
	t.Helper()

	dsn := os.Getenv("TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("TEST_POSTGRES_DSN is not set")
	}
	u, err := url.Parse(dsn)
	if err != nil {
		t.Fatalf("parse TEST_POSTGRES_DSN: %v", err)
	}
	if name := strings.TrimPrefix(u.Path, "/"); !strings.HasSuffix(name, "_test") {
		t.Fatalf("TEST_POSTGRES_DSN must point to a database ending with _test, got %q", name)
	}

	db, err := Open(context.Background(), dsn)
	if err != nil {
		t.Fatalf("open test db: %v", err)
	}
	t.Cleanup(func() { db.Close() })

	if err := Migrate(db); err != nil {
		t.Fatalf("migrate test db: %v", err)
	}
	if _, err := db.Exec("TRUNCATE TABLE users RESTART IDENTITY"); err != nil {
		t.Fatalf("truncate users: %v", err)
	}
	return db
}

func TestUserRepository(t *testing.T) {
	db := openTestDB(t)
	repo := NewUserRepository(db)
	ctx := context.Background()

	if _, err := repo.GetByEmail(ctx, "user@mail.ru"); !errors.Is(err, domain.ErrUserNotFound) {
		t.Fatalf("expected ErrUserNotFound, got %v", err)
	}

	u := domain.User{Email: "user@mail.ru", PasswordHash: "hash"}
	if err := repo.Create(ctx, &u); err != nil {
		t.Fatalf("create user: %v", err)
	}
	if u.ID == 0 || u.CreatedAt.IsZero() {
		t.Errorf("expected id and created_at to be filled, got %+v", u)
	}

	dup := domain.User{Email: "user@mail.ru", PasswordHash: "other"}
	if err := repo.Create(ctx, &dup); !errors.Is(err, domain.ErrEmailTaken) {
		t.Errorf("expected ErrEmailTaken for duplicate email, got %v", err)
	}

	got, err := repo.GetByEmail(ctx, "user@mail.ru")
	if err != nil {
		t.Fatalf("get user: %v", err)
	}
	if got.ID != u.ID || got.PasswordHash != "hash" || !got.CreatedAt.Equal(u.CreatedAt) {
		t.Errorf("unexpected user %+v, want %+v", got, u)
	}
}

func TestMigrateIsIdempotent(t *testing.T) {
	db := openTestDB(t)
	if err := Migrate(db); err != nil {
		t.Errorf("second migrate must be a no-op, got %v", err)
	}
}
