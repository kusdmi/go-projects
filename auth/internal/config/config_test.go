package config

import (
	"testing"
	"time"
)

func TestLoad(t *testing.T) {
	const secret = "0123456789abcdef0123456789abcdef"
	tests := []struct {
		name    string
		env     map[string]string
		wantErr bool
		wantTTL time.Duration
	}{
		{"defaults", map[string]string{"JWT_SECRET": secret}, false, 24 * time.Hour},
		{"custom ttl", map[string]string{"JWT_SECRET": secret, "JWT_TTL": "15m"}, false, 15 * time.Minute},
		{"no secret", map[string]string{}, true, 0},
		{"short secret", map[string]string{"JWT_SECRET": "change-me"}, true, 0},
		{"bad ttl", map[string]string{"JWT_SECRET": secret, "JWT_TTL": "day"}, true, 0},
		{"negative ttl", map[string]string{"JWT_SECRET": secret, "JWT_TTL": "-1h"}, true, 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("POSTGRES_DSN", "postgres://localhost/test")
			t.Setenv("JWT_SECRET", "")
			for k, v := range tt.env {
				t.Setenv(k, v)
			}

			cfg, err := Load()
			if (err != nil) != tt.wantErr {
				t.Fatalf("Load() error = %v, wantErr %v", err, tt.wantErr)
			}
			if !tt.wantErr && cfg.JWTTTL != tt.wantTTL {
				t.Errorf("expected JWT_TTL %v, got %v", tt.wantTTL, cfg.JWTTTL)
			}
		})
	}
}
