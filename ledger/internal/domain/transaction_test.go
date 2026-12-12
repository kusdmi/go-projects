package domain

import "testing"

func TestTransactionValidate(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		tx      Transaction
		wantErr bool
	}{
		{"valid", Transaction{UserID: 1, Amount: 10000, Category: "food"}, false},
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
		})
	}
}
