package domain

import (
	"errors"
	"testing"
)

func TestParseAmount(t *testing.T) {
	t.Parallel()

	tests := []struct {
		in      string
		want    int64
		wantErr bool
	}{
		{"1250.50", 125050, false},
		{"1250.5", 125050, false},
		{"1250", 125000, false},
		{"0.01", 1, false},
		{" 450 ", 45000, false},
		{"-50", -5000, false},
		{"999999999999.99", MaxAmount, false},
		{"1000000000000", 0, true},
		{"99999999999999999999", 0, true},
		{"1.234", 0, true},
		{"1e3", 0, true},
		{"12.", 0, true},
		{".5", 0, true},
		{"", 0, true},
		{"abc", 0, true},
		{"1,50", 0, true},
	}

	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			t.Parallel()
			got, err := ParseAmount(tt.in)
			if tt.wantErr {
				if !errors.Is(err, ErrInvalidAmount) {
					t.Fatalf("ParseAmount(%q) error = %v, want ErrInvalidAmount", tt.in, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("ParseAmount(%q) unexpected error: %v", tt.in, err)
			}
			if got != tt.want {
				t.Errorf("ParseAmount(%q) = %d, want %d", tt.in, got, tt.want)
			}
		})
	}
}

func TestFormatAmount(t *testing.T) {
	t.Parallel()

	tests := []struct {
		in   int64
		want string
	}{
		{125050, "1250.50"},
		{45000, "450.00"},
		{1, "0.01"},
		{0, "0.00"},
		{-5005, "-50.05"},
	}

	for _, tt := range tests {
		if got := FormatAmount(tt.in); got != tt.want {
			t.Errorf("FormatAmount(%d) = %q, want %q", tt.in, got, tt.want)
		}
	}
}
