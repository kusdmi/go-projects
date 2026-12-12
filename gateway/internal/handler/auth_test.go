package handler

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"example.com/finance/gateway/internal/client"
)

type fakeAuth struct {
	err   error
	calls int
}

func (f *fakeAuth) Register(_ context.Context, email, _ string) (client.User, error) {
	f.calls++
	if f.err != nil {
		return client.User{}, f.err
	}
	return client.User{ID: 1, Email: email, CreatedAt: time.Date(2025, 9, 10, 12, 0, 0, 0, time.UTC)}, nil
}

func (f *fakeAuth) Login(context.Context, string, string) (string, error) {
	f.calls++
	if f.err != nil {
		return "", f.err
	}
	return "signed-token", nil
}

func TestRegister(t *testing.T) {
	tests := []struct {
		name       string
		auth       *fakeAuth
		body       string
		wantStatus int
		wantCode   string
		wantCalls  int
	}{
		{"created", &fakeAuth{}, `{"email":"user@mail.ru","password":"secret123"}`, http.StatusCreated, "", 1},
		{"bad json", &fakeAuth{}, `{"email":`, http.StatusBadRequest, "validation_error", 0},
		{"no email", &fakeAuth{}, `{"password":"secret123"}`, http.StatusBadRequest, "validation_error", 0},
		{"no password", &fakeAuth{}, `{"email":"user@mail.ru"}`, http.StatusBadRequest, "validation_error", 0},
		{"auth validation", &fakeAuth{err: status.Error(codes.InvalidArgument, "password must be at least 8 characters")},
			`{"email":"user@mail.ru","password":"123"}`, http.StatusBadRequest, "validation_error", 1},
		{"email taken", &fakeAuth{err: status.Error(codes.AlreadyExists, "email is already registered")},
			`{"email":"user@mail.ru","password":"secret123"}`, http.StatusConflict, "already_exists", 1},
		{"auth unavailable", &fakeAuth{err: status.Error(codes.Unavailable, "connection refused")},
			`{"email":"user@mail.ru","password":"secret123"}`, http.StatusServiceUnavailable, "unavailable", 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := doRequest(t, NewRouter(&fakeLedger{}, tt.auth, testSecret), http.MethodPost, "/api/auth/register", tt.body)

			if w.Code != tt.wantStatus {
				t.Errorf("expected status %d, got %d", tt.wantStatus, w.Code)
			}
			if tt.auth.calls != tt.wantCalls {
				t.Errorf("expected %d calls to auth, got %d", tt.wantCalls, tt.auth.calls)
			}
			if tt.wantCode != "" {
				assertError(t, w, tt.wantCode)
				return
			}
			var resp UserResponse
			if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
				t.Fatalf("decode response: %v", err)
			}
			if resp.ID != 1 || resp.Email != "user@mail.ru" || resp.CreatedAt.IsZero() {
				t.Errorf("unexpected response: %+v", resp)
			}
		})
	}
}

func TestLogin(t *testing.T) {
	tests := []struct {
		name       string
		auth       *fakeAuth
		body       string
		wantStatus int
		wantCode   string
	}{
		{"ok", &fakeAuth{}, `{"email":"user@mail.ru","password":"secret123"}`, http.StatusOK, ""},
		{"no password", &fakeAuth{}, `{"email":"user@mail.ru"}`, http.StatusBadRequest, "validation_error"},
		{"wrong credentials", &fakeAuth{err: status.Error(codes.Unauthenticated, "invalid email or password")},
			`{"email":"user@mail.ru","password":"wrong-pass"}`, http.StatusUnauthorized, "unauthorized"},
		{"auth failure", &fakeAuth{err: status.Error(codes.Internal, "internal error")},
			`{"email":"user@mail.ru","password":"secret123"}`, http.StatusInternalServerError, "internal_error"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := doRequest(t, NewRouter(&fakeLedger{}, tt.auth, testSecret), http.MethodPost, "/api/auth/login", tt.body)

			if w.Code != tt.wantStatus {
				t.Errorf("expected status %d, got %d", tt.wantStatus, w.Code)
			}
			if tt.wantCode != "" {
				assertError(t, w, tt.wantCode)
				return
			}
			var resp TokenResponse
			if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
				t.Fatalf("decode response: %v", err)
			}
			if resp.Token != "signed-token" {
				t.Errorf("expected token in response, got %+v", resp)
			}
		})
	}
}
