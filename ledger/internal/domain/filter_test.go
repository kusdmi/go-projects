package domain

import (
	"errors"
	"testing"
)

func TestTransactionFilterValidate(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		f       TransactionFilter
		wantErr bool
	}{
		{"empty", TransactionFilter{}, false},
		{"only category", TransactionFilter{Category: "food"}, false},
		{"only from", TransactionFilter{From: "2025-09-01"}, false},
		{"only to", TransactionFilter{To: "2025-09-30"}, false},
		{"period", TransactionFilter{From: "2025-09-01", To: "2025-09-30"}, false},
		{"from after to", TransactionFilter{From: "2025-09-30", To: "2025-09-01"}, true},
		{"bad from", TransactionFilter{From: "01.09.2025"}, true},
		{"impossible to", TransactionFilter{To: "2025-02-30"}, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			err := tt.f.Validate()
			if (err != nil) != tt.wantErr {
				t.Fatalf("Validate() error = %v, wantErr %v", err, tt.wantErr)
			}
			var ve *ValidationError
			if err != nil && !errors.As(err, &ve) {
				t.Errorf("expected *ValidationError, got %T", err)
			}
		})
	}
}
