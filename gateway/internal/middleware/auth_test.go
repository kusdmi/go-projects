package middleware

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

var testSecret = []byte("test-secret-test-secret-test-secret")

func sign(t *testing.T, method jwt.SigningMethod, key any, claims jwt.Claims) string {
	t.Helper()
	signed, err := jwt.NewWithClaims(method, claims).SignedString(key)
	if err != nil {
		t.Fatalf("sign token: %v", err)
	}
	return signed
}

func claimsFor(sub string, exp time.Time) jwt.RegisteredClaims {
	return jwt.RegisteredClaims{Subject: sub, ExpiresAt: jwt.NewNumericDate(exp)}
}

func TestJWT(t *testing.T) {
	future := time.Now().Add(time.Hour)
	valid := sign(t, jwt.SigningMethodHS256, testSecret, claimsFor("42", future))

	tests := []struct {
		name       string
		header     string
		wantStatus int
		wantUserID int64
	}{
		{"valid token", "Bearer " + valid, http.StatusOK, 42},
		{"scheme in lower case", "bearer " + valid, http.StatusOK, 42},
		{"no header", "", http.StatusUnauthorized, 0},
		{"token without scheme", valid, http.StatusUnauthorized, 0},
		{"basic auth", "Basic dXNlcjpwYXNz", http.StatusUnauthorized, 0},
		{"empty token", "Bearer ", http.StatusUnauthorized, 0},
		{"garbage", "Bearer not.a.token", http.StatusUnauthorized, 0},
		{"other secret", "Bearer " + sign(t, jwt.SigningMethodHS256, []byte("another-secret-another-secret-123"), claimsFor("42", future)),
			http.StatusUnauthorized, 0},
		{"expired", "Bearer " + sign(t, jwt.SigningMethodHS256, testSecret, claimsFor("42", time.Now().Add(-time.Minute))),
			http.StatusUnauthorized, 0},
		{"no exp", "Bearer " + sign(t, jwt.SigningMethodHS256, testSecret, jwt.RegisteredClaims{Subject: "42"}),
			http.StatusUnauthorized, 0},
		{"other algorithm", "Bearer " + sign(t, jwt.SigningMethodHS512, testSecret, claimsFor("42", future)),
			http.StatusUnauthorized, 0},
		{"alg none", "Bearer " + sign(t, jwt.SigningMethodNone, jwt.UnsafeAllowNoneSignatureType, claimsFor("42", future)),
			http.StatusUnauthorized, 0},
		{"sub not a number", "Bearer " + sign(t, jwt.SigningMethodHS256, testSecret, claimsFor("admin", future)),
			http.StatusUnauthorized, 0},
		{"sub zero", "Bearer " + sign(t, jwt.SigningMethodHS256, testSecret, claimsFor("0", future)),
			http.StatusUnauthorized, 0},
		{"no sub", "Bearer " + sign(t, jwt.SigningMethodHS256, testSecret, claimsFor("", future)),
			http.StatusUnauthorized, 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var gotUserID int64
			h := JWT(testSecret)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				id, ok := UserID(r.Context())
				if !ok {
					t.Error("user id is not in context")
				}
				gotUserID = id
			}))

			req := httptest.NewRequest(http.MethodGet, "/api/budgets", nil)
			if tt.header != "" {
				req.Header.Set("Authorization", tt.header)
			}
			w := httptest.NewRecorder()
			h.ServeHTTP(w, req)

			if w.Code != tt.wantStatus {
				t.Fatalf("expected status %d, got %d", tt.wantStatus, w.Code)
			}
			if gotUserID != tt.wantUserID {
				t.Errorf("expected user id %d, got %d", tt.wantUserID, gotUserID)
			}
			if tt.wantStatus == http.StatusUnauthorized {
				if w.Header().Get("WWW-Authenticate") != "Bearer" {
					t.Errorf("expected WWW-Authenticate: Bearer, got %q", w.Header().Get("WWW-Authenticate"))
				}
				if !strings.Contains(w.Body.String(), `"code":"unauthorized"`) {
					t.Errorf("unexpected body: %s", w.Body.String())
				}
			}
		})
	}
}

func TestUserIDWithoutJWT(t *testing.T) {
	if id, ok := UserID(httptest.NewRequest(http.MethodGet, "/", nil).Context()); ok || id != 0 {
		t.Errorf("expected no user id, got %d", id)
	}
}
