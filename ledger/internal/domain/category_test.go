package domain

import "testing"

func TestNormalizeCategory(t *testing.T) {
	t.Parallel()

	tests := []struct {
		in, want string
	}{
		{"food", "food"},
		{"  Food ", "food"},
		{"ТАКСИ", "такси"},
		{"   ", ""},
	}

	for _, tt := range tests {
		if got := NormalizeCategory(tt.in); got != tt.want {
			t.Errorf("NormalizeCategory(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}
