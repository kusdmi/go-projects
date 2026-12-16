package usecase

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"example.com/finance/ledger/internal/domain"
)

func TestImportTransactions(t *testing.T) {
	food := domain.Budget{UserID: 1, Category: "food", Limit: 100000}

	csv := "date,amount,category,description\n" +
		"2025-09-01,600,food,shop\n" +
		"2025-09-02,abc,food,\n" +
		"2025-09-03,500,Food,shop\n" +
		"2025-09-04,300,taxi,\n" +
		"2025-10-01,500,food,next month\n"

	txs := &fakeTransactions{budgets: []domain.Budget{food}}
	svc := newService(&fakeBudgets{}, txs, Caches{})

	res, err := svc.ImportTransactions(context.Background(), 1, []byte(csv))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if res.Total != 5 || res.Imported != 3 || res.Failed() != 2 {
		t.Errorf("expected total=5 imported=3 failed=2, got total=%d imported=%d failed=%d",
			res.Total, res.Imported, res.Failed())
	}
	wantLines := []int{3, 4}
	var gotLines []int
	for _, e := range res.Errors {
		gotLines = append(gotLines, e.Line)
	}
	if !reflect.DeepEqual(gotLines, wantLines) {
		t.Errorf("expected errors on lines %v, got %+v", wantLines, res.Errors)
	}
	if msg := res.Errors[1].Message; msg != `budget exceeded for category "food": limit=1000.00, would be=1100.00` {
		t.Errorf("unexpected budget error message %q", msg)
	}

	if len(txs.items) != 3 {
		t.Fatalf("expected 3 saved transactions, got %+v", txs.items)
	}
	if txs.batchCalls != 1 || txs.writes[1] != 1 {
		t.Errorf("expected one batch and one version bump, got %d batches, version %d", txs.batchCalls, txs.writes[1])
	}
	for _, tx := range txs.items {
		if tx.UserID != 1 {
			t.Errorf("expected transactions of user 1, got %+v", tx)
		}
	}
}

func TestImportTransactionsNothingImported(t *testing.T) {
	food := domain.Budget{UserID: 1, Category: "food", Limit: 100}

	tests := []struct {
		name string
		csv  string
	}{
		{"invalid row", "date,amount,category,description\n2025-09-01,-1,food,\n"},
		{"over budget", "date,amount,category,description\n2025-09-01,5,food,\n"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			txs := &fakeTransactions{budgets: []domain.Budget{food}}
			svc := newService(&fakeBudgets{}, txs, Caches{})

			res, err := svc.ImportTransactions(context.Background(), 1, []byte(tt.csv))
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if res.Total != 1 || res.Imported != 0 || res.Failed() != 1 {
				t.Errorf("unexpected result %+v", res)
			}
			if txs.writes[1] != 0 {
				t.Errorf("version must not change when nothing is saved, got %d", txs.writes[1])
			}
		})
	}
}

func TestImportTransactionsErrors(t *testing.T) {
	dbErr := errors.New("connection refused")

	tests := []struct {
		name    string
		userID  int64
		csv     string
		txs     *fakeTransactions
		wantErr error
	}{
		{"no user", 0, "date,amount,category,description\n", &fakeTransactions{}, domain.ErrUserRequired},
		{"repository error", 1, "date,amount,category,description\n2025-09-01,1,food,\n", &fakeTransactions{addErr: dbErr}, dbErr},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := newService(&fakeBudgets{}, tt.txs, Caches{})
			if _, err := svc.ImportTransactions(context.Background(), tt.userID, []byte(tt.csv)); !errors.Is(err, tt.wantErr) {
				t.Errorf("expected %v, got %v", tt.wantErr, err)
			}
		})
	}
}

func TestImportTransactionsInvalidFile(t *testing.T) {
	svc := newService(&fakeBudgets{}, &fakeTransactions{}, Caches{})

	_, err := svc.ImportTransactions(context.Background(), 1, []byte("amount,date\n"))
	var ve *domain.ValidationError
	if !errors.As(err, &ve) {
		t.Errorf("expected validation error, got %v", err)
	}
}

func TestImportTransactionsSavesNothingOnRepositoryFailure(t *testing.T) {
	dbErr := errors.New("connection refused")
	txs := &fakeTransactions{addErr: dbErr, failAt: 2}
	svc := newService(&fakeBudgets{}, txs, Caches{})

	csv := "date,amount,category,description\n2025-09-01,1,food,\n2025-09-02,1,food,\n"
	if _, err := svc.ImportTransactions(context.Background(), 1, []byte(csv)); !errors.Is(err, dbErr) {
		t.Fatalf("expected %v, got %v", dbErr, err)
	}
	if len(txs.items) != 0 || txs.writes[1] != 0 {
		t.Errorf("expected nothing saved and no version change, got %+v, version %d", txs.items, txs.writes[1])
	}
}
