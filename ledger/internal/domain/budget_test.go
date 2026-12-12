package domain

import (
	"errors"
	"testing"
)

func TestBudgetValidate(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		b       Budget
		wantErr bool
	}{
		{"valid", Budget{UserID: 1, Category: "food", Limit: 100000}, false},
		{"zero limit", Budget{UserID: 1, Category: "food", Limit: 0}, true},
		{"negative limit", Budget{UserID: 1, Category: "food", Limit: -10000}, true},
		{"empty category", Budget{UserID: 1, Category: "", Limit: 100000}, true},
		{"blank category", Budget{UserID: 1, Category: "   ", Limit: 100000}, true},
		{"no user", Budget{Category: "food", Limit: 100000}, true},
		{"too large", Budget{UserID: 1, Category: "food", Limit: MaxAmount + 1}, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			err := tt.b.Validate()
			if (err != nil) != tt.wantErr {
				t.Errorf("Budget.Validate() error = %v, wantErr %v", err, tt.wantErr)
			}
			var ve *ValidationError
			if err != nil && !errors.As(err, &ve) {
				t.Errorf("expected *ValidationError, got %T", err)
			}
		})
	}
}

func TestBudgetCheckSpending(t *testing.T) {
	t.Parallel()

	b := Budget{UserID: 1, Category: "food", Limit: 100000}
	tests := []struct {
		name       string
		monthSpent int64
		amount     int64
		wantErr    bool
	}{
		{"nothing spent", 0, 50000, false},
		{"exactly the limit", 60000, 40000, false},
		{"one kopeck over", 60000, 40001, true},
		{"already over", 120000, 1, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			err := b.CheckSpending(tt.monthSpent, tt.amount)
			if tt.wantErr != errors.Is(err, ErrBudgetExceeded) {
				t.Errorf("CheckSpending(%d, %d) error = %v, wantErr %v", tt.monthSpent, tt.amount, err, tt.wantErr)
			}
		})
	}
}
