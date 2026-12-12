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
			want: Report{From: "2025-09-01", To: "2025-09-30", Months: 1, Categories: []CategorySummary{}},
		},
		{
			name:  "spending without budgets",
			spent: map[string]int64{"taxi": 30000, "food": 45050},
			want: Report{From: "2025-09-01", To: "2025-09-30", Months: 1, Total: 75050, Categories: []CategorySummary{
				{Category: "food", Spent: 45050},
				{Category: "taxi", Spent: 30000},
			}},
		},
		{
			name:    "budgets with and without spending",
			spent:   map[string]int64{"food": 45050, "taxi": 30000},
			budgets: []Budget{{Category: "food", Limit: 100000}, {Category: "cinema", Limit: 200000}},
			want: Report{From: "2025-09-01", To: "2025-09-30", Months: 1, Total: 75050, Categories: []CategorySummary{
				{Category: "cinema", Limit: 200000, Percent: 0},
				{Category: "food", Spent: 45050, Limit: 100000, Percent: 45.05},
				{Category: "taxi", Spent: 30000},
			}},
		},
		{
			name:    "over budget and rounding",
			spent:   map[string]int64{"food": 150000, "taxi": 10000},
			budgets: []Budget{{Category: "food", Limit: 100000}, {Category: "taxi", Limit: 30000}},
			want: Report{From: "2025-09-01", To: "2025-09-30", Months: 1, Total: 160000, Categories: []CategorySummary{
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

func TestMonthsInPeriod(t *testing.T) {
	t.Parallel()

	tests := []struct {
		from, to string
		want     int
	}{
		{"2025-09-01", "2025-09-30", 1},
		{"2025-09-10", "2025-09-10", 1},
		{"2025-01-31", "2025-02-01", 2},
		{"2025-01-01", "2025-02-28", 2},
		{"2025-01-15", "2025-03-15", 3},
		{"2024-12-01", "2025-01-31", 2},
		{"2024-01-01", "2024-12-31", 12},
		{"2023-11-20", "2025-02-03", 16},
		{"2025-02-01", "2025-01-01", 1},
		{"bad", "2025-01-01", 1},
	}

	for _, tt := range tests {
		if got := MonthsInPeriod(tt.from, tt.to); got != tt.want {
			t.Errorf("MonthsInPeriod(%q, %q) = %d, want %d", tt.from, tt.to, got, tt.want)
		}
	}
}

func TestBuildReportScalesLimitByMonths(t *testing.T) {
	t.Parallel()

	spent := map[string]int64{"food": 150000}
	budgets := []Budget{{Category: "food", Limit: 100000}, {Category: "taxi", Limit: 30000}}

	got := BuildReport("2025-01-20", "2025-02-10", spent, budgets)
	want := Report{From: "2025-01-20", To: "2025-02-10", Months: 2, Total: 150000, Categories: []CategorySummary{
		{Category: "food", Spent: 150000, Limit: 200000, Percent: 75},
		{Category: "taxi", Limit: 60000},
	}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("BuildReport() =\n%+v\nwant\n%+v", got, want)
	}
}
