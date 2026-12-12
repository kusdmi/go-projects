package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"example.com/finance/ledger"
)

type fakeLedger struct {
	budgets []ledger.Budget
	txs     []ledger.Transaction
	addErr  error
	listErr error
}

func (f *fakeLedger) AddTransaction(_ context.Context, tx *ledger.Transaction) error {
	if f.addErr != nil {
		return f.addErr
	}
	tx.ID = len(f.txs) + 1
	f.txs = append(f.txs, *tx)
	return nil
}

func (f *fakeLedger) ListTransactions(context.Context) ([]ledger.Transaction, error) {
	return f.txs, f.listErr
}

func (f *fakeLedger) SetBudget(_ context.Context, b ledger.Budget) error {
	f.budgets = append(f.budgets, b)
	return nil
}

func (f *fakeLedger) ListBudgets(context.Context) ([]ledger.Budget, error) {
	return f.budgets, f.listErr
}

func (f *fakeLedger) GetReportSummary(context.Context, string, string) (map[string]float64, error) {
	return map[string]float64{"food": 450}, nil
}

func doRequest(t *testing.T, h http.Handler, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	return w
}

func TestPing(t *testing.T) {
	w := doRequest(t, NewRouter(&fakeLedger{}), http.MethodGet, "/ping", "")

	if w.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", w.Code)
	}
	if body := strings.TrimSpace(w.Body.String()); body != `{"status":"ok"}` {
		t.Errorf("unexpected body: %s", body)
	}
}

func TestBudgetHandlers(t *testing.T) {
	t.Run("create budget", func(t *testing.T) {
		fake := &fakeLedger{}
		w := doRequest(t, NewRouter(fake), http.MethodPost, "/api/budgets", `{"category":"food","limit":5000}`)

		if w.Code != http.StatusCreated {
			t.Errorf("expected status 201, got %d", w.Code)
		}
		if ct := w.Header().Get("Content-Type"); !strings.Contains(ct, "application/json") {
			t.Errorf("expected application/json, got %s", ct)
		}
		if len(fake.budgets) != 1 {
			t.Errorf("expected budget to be saved, got %d", len(fake.budgets))
		}
	})

	t.Run("get budgets", func(t *testing.T) {
		fake := &fakeLedger{budgets: []ledger.Budget{{Category: "food", Limit: 5000}}}
		w := doRequest(t, NewRouter(fake), http.MethodGet, "/api/budgets", "")

		if w.Code != http.StatusOK {
			t.Errorf("expected status 200, got %d", w.Code)
		}
		var resp []BudgetResponse
		if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
			t.Fatalf("failed to decode response: %v", err)
		}
		if len(resp) != 1 || resp[0].Category != "food" || resp[0].Limit != 5000 {
			t.Errorf("unexpected response body: %+v", resp)
		}
	})

	t.Run("create budget bad request", func(t *testing.T) {
		fake := &fakeLedger{}
		w := doRequest(t, NewRouter(fake), http.MethodPost, "/api/budgets", `{"category":"","limit":-100}`)

		if w.Code != http.StatusBadRequest {
			t.Errorf("expected status 400, got %d", w.Code)
		}
		if len(fake.budgets) != 0 {
			t.Error("invalid budget must not be saved")
		}
	})
}

func TestTransactionHandlers(t *testing.T) {
	tests := []struct {
		name       string
		fake       *fakeLedger
		body       string
		wantStatus int
	}{
		{
			name:       "create valid transaction",
			fake:       &fakeLedger{},
			body:       `{"amount":450,"category":"food","description":"lunch","date":"2025-09-10"}`,
			wantStatus: http.StatusCreated,
		},
		{
			name:       "budget exceeded",
			fake:       &fakeLedger{addErr: fmt.Errorf("%w for category %q", ledger.ErrBudgetExceeded, "food")},
			body:       `{"amount":5000,"category":"food","description":"shopping","date":"2025-09-11"}`,
			wantStatus: http.StatusConflict,
		},
		{
			name:       "bad json",
			fake:       &fakeLedger{},
			body:       `{"amount": -50, "category": "food"`,
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "negative amount",
			fake:       &fakeLedger{},
			body:       `{"amount":-50,"category":"food","date":"2025-09-10"}`,
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "ledger failure",
			fake:       &fakeLedger{addErr: errors.New("db is down")},
			body:       `{"amount":450,"category":"food","date":"2025-09-10"}`,
			wantStatus: http.StatusInternalServerError,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := doRequest(t, NewRouter(tt.fake), http.MethodPost, "/api/transactions", tt.body)
			if w.Code != tt.wantStatus {
				t.Errorf("expected status %d, got %d", tt.wantStatus, w.Code)
			}
		})
	}

	t.Run("generated id is returned", func(t *testing.T) {
		w := doRequest(t, NewRouter(&fakeLedger{}), http.MethodPost, "/api/transactions",
			`{"amount":450,"category":"food","date":"2025-09-10"}`)

		var resp TransactionResponse
		if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
			t.Fatalf("failed to decode response: %v", err)
		}
		if resp.ID == 0 {
			t.Errorf("expected generated ID, got 0")
		}
	})

	t.Run("get transactions", func(t *testing.T) {
		fake := &fakeLedger{txs: []ledger.Transaction{{ID: 1, Amount: 450, Category: "food", Date: "2025-09-10"}}}
		w := doRequest(t, NewRouter(fake), http.MethodGet, "/api/transactions", "")

		if w.Code != http.StatusOK {
			t.Errorf("expected status 200, got %d", w.Code)
		}
		var resp []TransactionResponse
		if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
			t.Fatalf("failed to decode response: %v", err)
		}
		if len(resp) != 1 || resp[0].Amount != 450 || resp[0].Category != "food" {
			t.Errorf("unexpected response body: %+v", resp)
		}
	})
}

func TestReportSummaryHandler(t *testing.T) {
	tests := []struct {
		name       string
		query      string
		wantStatus int
	}{
		{"both dates", "?from=2025-09-01&to=2025-09-30", http.StatusOK},
		{"missing to", "?from=2025-09-01", http.StatusBadRequest},
		{"no params", "", http.StatusBadRequest},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := doRequest(t, NewRouter(&fakeLedger{}), http.MethodGet, "/api/reports/summary"+tt.query, "")
			if w.Code != tt.wantStatus {
				t.Errorf("expected status %d, got %d", tt.wantStatus, w.Code)
			}
		})
	}
}
