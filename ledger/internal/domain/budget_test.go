package domain

import "testing"

func TestBudgetValidate(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		b       Budget
		wantErr bool
	}{
		{"valid", Budget{Category: "food", Limit: 1000}, false},
		{"zero limit", Budget{Category: "food", Limit: 0}, true},
		{"negative limit", Budget{Category: "food", Limit: -100}, true},
		{"empty category", Budget{Category: "", Limit: 1000}, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			err := tt.b.Validate()
			if (err != nil) != tt.wantErr {
				t.Errorf("Budget.Validate() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}
