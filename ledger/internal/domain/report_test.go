package domain

import (
	"errors"
	"reflect"
	"testing"
)

func TestValidatePeriod(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		from, to string
		wantErr  bool
	}{
		{"month", "2025-09-01", "2025-09-30", false},
		{"one day", "2025-09-10", "2025-09-10", false},
		{"from after to", "2025-09-30", "2025-09-01", true},
		{"missing from", "", "2025-09-30", true},
		{"missing to", "2025-09-01", "", true},
		{"bad from", "01.09.2025", "2025-09-30", true},
		{"impossible to", "2025-09-01", "2025-09-31", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			err := ValidatePeriod(tt.from, tt.to)
			if (err != nil) != tt.wantErr {
				t.Fatalf("ValidatePeriod(%q, %q) error = %v, wantErr %v", tt.from, tt.to, err, tt.wantErr)
			}
			var ve *ValidationError
			if err != nil && !errors.As(err, &ve) {
				t.Errorf("expected *ValidationError, got %T", err)
			}
		})
	}
}

func TestBuildReport(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		spent   map[string]int64
		budgets []Budget
		want    Report
	}{
		{
			name: "empty",
			want: Report{From: "2025-09-01", To: "2025-09-30", Categories: []CategorySummary{}},
		},
		{
			name:  "spending without budgets",
			spent: map[string]int64{"taxi": 30000, "food": 45050},
			want: Report{From: "2025-09-01", To: "2025-09-30", Total: 75050, Categories: []CategorySummary{
				{Category: "food", Spent: 45050},
				{Category: "taxi", Spent: 30000},
			}},
		},
		{
			name:    "budgets with and without spending",
			spent:   map[string]int64{"food": 45050, "taxi": 30000},
			budgets: []Budget{{Category: "food", Limit: 100000}, {Category: "cinema", Limit: 200000}},
			want: Report{From: "2025-09-01", To: "2025-09-30", Total: 75050, Categories: []CategorySummary{
				{Category: "cinema", Limit: 200000, Percent: 0},
				{Category: "food", Spent: 45050, Limit: 100000, Percent: 45.05},
				{Category: "taxi", Spent: 30000},
			}},
		},
		{
			name:    "over budget and rounding",
			spent:   map[string]int64{"food": 150000, "taxi": 10000},
			budgets: []Budget{{Category: "food", Limit: 100000}, {Category: "taxi", Limit: 30000}},
			want: Report{From: "2025-09-01", To: "2025-09-30", Total: 160000, Categories: []CategorySummary{
				{Category: "food", Spent: 150000, Limit: 100000, Percent: 150},
				{Category: "taxi", Spent: 10000, Limit: 30000, Percent: 33.33},
			}},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := BuildReport("2025-09-01", "2025-09-30", tt.spent, tt.budgets)
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("BuildReport() =\n%+v\nwant\n%+v", got, tt.want)
			}
		})
	}
}
