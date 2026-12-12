package domain

import (
	"errors"
	"reflect"
	"strings"
	"testing"
)

func TestParseTransactionsCSV(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		in       string
		wantRows []ImportRow
		wantErrs []ImportError
	}{
		{
			name: "valid rows",
			in: "date,amount,category,description\n" +
				"2025-09-10,450.50, Food ,lunch\n" +
				"2025-09-11,1200,taxi,\n",
			wantRows: []ImportRow{
				{Line: 2, Transaction: Transaction{UserID: 1, Amount: 45050, Category: "food", Description: "lunch", Date: "2025-09-10"}},
				{Line: 3, Transaction: Transaction{UserID: 1, Amount: 120000, Category: "taxi", Date: "2025-09-11"}},
			},
		},
		{
			name: "header with BOM, spaces and upper case",
			in:   "\ufeffDate, Amount ,CATEGORY,description\r\n2025-09-10,1,food,x\r\n",
			wantRows: []ImportRow{
				{Line: 2, Transaction: Transaction{UserID: 1, Amount: 100, Category: "food", Description: "x", Date: "2025-09-10"}},
			},
		},
		{
			name: "invalid rows are reported with line numbers",
			in: "date,amount,category,description\n" +
				"10.09.2025,100,food,\n" +
				"2025-09-10,abc,food,\n" +
				"2025-09-10,-5,food,\n" +
				"2025-09-10,0,food,\n" +
				"2025-09-10,100,  ,\n" +
				"2025-09-10,100,food\n" +
				"2025-09-10,100,food,ok\n",
			wantRows: []ImportRow{
				{Line: 8, Transaction: Transaction{UserID: 1, Amount: 10000, Category: "food", Description: "ok", Date: "2025-09-10"}},
			},
			wantErrs: []ImportError{
				{Line: 2, Message: "transaction date must be in YYYY-MM-DD format"},
				{Line: 3, Message: `invalid amount "abc": expected a number with at most 2 decimal places`},
				{Line: 4, Message: "transaction amount must be positive"},
				{Line: 5, Message: "transaction amount must be positive"},
				{Line: 6, Message: "transaction category cannot be empty"},
				{Line: 7, Message: "expected 4 columns, got 3"},
			},
		},
		{
			name: "multiline description keeps line numbers right",
			in: "date,amount,category,description\n" +
				"2025-09-10,100,food,\"two\nlines\"\n" +
				"2025-09-10,bad,food,\n",
			wantRows: []ImportRow{
				{Line: 2, Transaction: Transaction{UserID: 1, Amount: 10000, Category: "food", Description: "two\nlines", Date: "2025-09-10"}},
			},
			wantErrs: []ImportError{
				{Line: 4, Message: `invalid amount "bad": expected a number with at most 2 decimal places`},
			},
		},
		{
			name: "header only",
			in:   "date,amount,category,description\n",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			rows, errs, err := ParseTransactionsCSV(strings.NewReader(tt.in), 1)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if !reflect.DeepEqual(rows, tt.wantRows) {
				t.Errorf("rows = %+v, want %+v", rows, tt.wantRows)
			}
			if !reflect.DeepEqual(errs, tt.wantErrs) {
				t.Errorf("errors = %+v, want %+v", errs, tt.wantErrs)
			}
		})
	}
}

func TestParseTransactionsCSVFileErrors(t *testing.T) {
	t.Parallel()

	tooMany := "date,amount,category,description\n" + strings.Repeat("2025-09-10,1,food,\n", MaxImportRows+1)

	tests := []struct {
		name    string
		in      string
		wantMsg string
	}{
		{"empty file", "", "csv file is empty"},
		{"no header", "2025-09-10,100,food,lunch\n", "csv header must be date,amount,category,description"},
		{"wrong column order", "amount,date,category,description\n", "csv header must be date,amount,category,description"},
		{"broken quotes", "date,amount,category,description\n2025-09-10,100,\"food,x\n", "invalid csv at line 2"},
		{"too many rows", tooMany, "csv file has too many rows, at most 1000 allowed"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			_, _, err := ParseTransactionsCSV(strings.NewReader(tt.in), 1)
			var ve *ValidationError
			if !errors.As(err, &ve) {
				t.Fatalf("expected ValidationError, got %v", err)
			}
			if !strings.HasPrefix(ve.Message, tt.wantMsg) {
				t.Errorf("message = %q, want prefix %q", ve.Message, tt.wantMsg)
			}
		})
	}
}

func TestParseTransactionsCSVMaxRows(t *testing.T) {
	t.Parallel()

	in := "date,amount,category,description\n" + strings.Repeat("2025-09-10,1,food,\n", MaxImportRows)
	rows, _, err := ParseTransactionsCSV(strings.NewReader(in), 1)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(rows) != MaxImportRows {
		t.Errorf("expected %d rows, got %d", MaxImportRows, len(rows))
	}
}
