package config

import "testing"

func TestLoad(t *testing.T) {
	tests := []struct {
		name    string
		env     map[string]string
		wantErr bool
	}{
		{"defaults", map[string]string{}, false},
		{"no secret", map[string]string{"JWT_SECRET": ""}, true},
		{"short secret", map[string]string{"JWT_SECRET": "change-me"}, true},
		{"bad ledger timeout", map[string]string{"LEDGER_TIMEOUT": "soon"}, true},
		{"zero auth timeout", map[string]string{"AUTH_TIMEOUT": "0s"}, true},
		{"bad log level", map[string]string{"LOG_LEVEL": "loud"}, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("JWT_SECRET", "0123456789abcdef0123456789abcdef")
			for k, v := range tt.env {
				t.Setenv(k, v)
			}

			_, err := Load()
			if (err != nil) != tt.wantErr {
				t.Errorf("Load() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}
