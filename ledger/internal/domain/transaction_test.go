package domain

import (
	"errors"
	"testing"
)

func TestTransactionValidate(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		tx      Transaction
		wantErr bool
	}{
		{"valid", Transaction{UserID: 1, Amount: 10000, Category: "food", Date: "2025-09-10"}, false},
		{"blank category", Transaction{UserID: 1, Amount: 10000, Category: "  ", Date: "2025-09-10"}, true},
		{"empty date", Transaction{UserID: 1, Amount: 10000, Category: "food"}, true},
		{"wrong date format", Transaction{UserID: 1, Amount: 10000, Category: "food", Date: "10.09.2025"}, true},
		{"impossible date", Transaction{UserID: 1, Amount: 10000, Category: "food", Date: "2025-02-30"}, true},
		{"no user", Transaction{Amount: 10000, Category: "food"}, true},
		{"too large", Transaction{UserID: 1, Amount: MaxAmount + 1, Category: "food"}, true},
		{"zero amount", Transaction{UserID: 1, Amount: 0, Category: "food"}, true},
		{"negative amount", Transaction{UserID: 1, Amount: -1000, Category: "food"}, true},
		{"empty category", Transaction{UserID: 1, Amount: 10000, Category: ""}, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			err := tt.tx.Validate()
			if (err != nil) != tt.wantErr {
				t.Errorf("Transaction.Validate() error = %v, wantErr %v", err, tt.wantErr)
			}
			var ve *ValidationError
			if err != nil && !errors.As(err, &ve) {
				t.Errorf("expected *ValidationError, got %T", err)
			}
		})
	}
}
