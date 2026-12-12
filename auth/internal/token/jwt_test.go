package token

import (
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

func TestIssue(t *testing.T) {
	secret := []byte("test-secret-test-secret-test-secret")
	now := time.Now().Truncate(time.Second)
	issuer := NewIssuer(secret, time.Hour)
	issuer.now = func() time.Time { return now }

	signed, err := issuer.Issue(42)
	if err != nil {
		t.Fatalf("issue: %v", err)
	}

	var claims jwt.RegisteredClaims
	_, err = jwt.ParseWithClaims(signed, &claims, func(*jwt.Token) (any, error) { return secret, nil },
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}))
	if err != nil {
		t.Fatalf("parse issued token: %v", err)
	}
	if claims.Subject != "42" {
		t.Errorf("expected sub 42, got %q", claims.Subject)
	}
	if !claims.IssuedAt.Time.Equal(now) || !claims.ExpiresAt.Time.Equal(now.Add(time.Hour)) {
		t.Errorf("unexpected iat %v and exp %v", claims.IssuedAt, claims.ExpiresAt)
	}
}

func TestIssuedTokenFailsWithOtherSecret(t *testing.T) {
	signed, err := NewIssuer([]byte("secret-one-secret-one-secret-one"), time.Hour).Issue(1)
	if err != nil {
		t.Fatalf("issue: %v", err)
	}

	_, err = jwt.Parse(signed, func(*jwt.Token) (any, error) { return []byte("secret-two-secret-two-secret-two"), nil })
	if err == nil {
		t.Error("token signed with another secret must be rejected")
	}
}
