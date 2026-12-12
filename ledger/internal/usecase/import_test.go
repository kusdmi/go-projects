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
	cache := &fakeCache{data: map[string][]byte{
		"report:summary:1:2025-09-01:2025-09-30": []byte("{}"),
		"report:summary:2:2025-09-01:2025-09-30": []byte("{}"),
	}}
	svc := New(&fakeBudgets{}, txs, Caches{Reports: cache})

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
	for _, tx := range txs.items {
		if tx.UserID != 1 {
			t.Errorf("expected transactions of user 1, got %+v", tx)
		}
	}

	if !reflect.DeepEqual(cache.deleted, []string{"report:summary:1:2025-09-01:2025-09-30"}) {
		t.Errorf("expected only reports of user 1 to be invalidated, got %v", cache.deleted)
	}
}

func TestImportTransactionsNothingImported(t *testing.T) {
	cache := &fakeCache{data: map[string][]byte{"report:summary:1:2025-09-01:2025-09-30": []byte("{}")}}
	svc := New(&fakeBudgets{}, &fakeTransactions{}, Caches{Reports: cache})

	res, err := svc.ImportTransactions(context.Background(), 1, []byte("date,amount,category,description\n2025-09-01,-1,food,\n"))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.Total != 1 || res.Imported != 0 || res.Failed() != 1 {
		t.Errorf("unexpected result %+v", res)
	}
	if len(cache.deleted) != 0 {
		t.Errorf("expected no invalidation when nothing is imported, got %v", cache.deleted)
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
			svc := New(&fakeBudgets{}, tt.txs, Caches{})
			if _, err := svc.ImportTransactions(context.Background(), tt.userID, []byte(tt.csv)); !errors.Is(err, tt.wantErr) {
				t.Errorf("expected %v, got %v", tt.wantErr, err)
			}
		})
	}
}

func TestImportTransactionsInvalidFile(t *testing.T) {
	svc := New(&fakeBudgets{}, &fakeTransactions{}, Caches{})

	_, err := svc.ImportTransactions(context.Background(), 1, []byte("amount,date\n"))
	var ve *domain.ValidationError
	if !errors.As(err, &ve) {
		t.Errorf("expected validation error, got %v", err)
	}
}

// flakyTransactions сохраняет ok транзакций, а потом возвращает err, как будто упала БД.
type flakyTransactions struct {
	*fakeTransactions
	ok  int
	err error
}

func (f *flakyTransactions) Add(ctx context.Context, tx *domain.Transaction, check func(domain.Budget, int64) error) error {
	if len(f.items) >= f.ok {
		return f.err
	}
	return f.fakeTransactions.Add(ctx, tx, check)
}

func TestImportTransactionsInvalidatesCacheOnPartialFailure(t *testing.T) {
	dbErr := errors.New("connection refused")
	txs := &flakyTransactions{fakeTransactions: &fakeTransactions{}, ok: 1, err: dbErr}
	cache := &fakeCache{data: map[string][]byte{"report:summary:1:2025-09-01:2025-09-30": []byte("{}")}}
	svc := New(&fakeBudgets{}, txs, Caches{Reports: cache})

	csv := "date,amount,category,description\n2025-09-01,1,food,\n2025-09-02,1,food,\n"
	if _, err := svc.ImportTransactions(context.Background(), 1, []byte(csv)); !errors.Is(err, dbErr) {
		t.Fatalf("expected %v, got %v", dbErr, err)
	}
	if len(cache.deleted) != 1 {
		t.Errorf("expected reports to be invalidated after the saved row, got %v", cache.deleted)
	}
}
