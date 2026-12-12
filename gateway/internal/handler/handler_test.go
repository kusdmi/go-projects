package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"example.com/finance/gateway/internal/client"
)

type fakeLedger struct {
	budgets  []client.Budget
	txs      []client.Transaction
	userIDs  []int64
	filter   client.TransactionFilter
	addErr   error
	listErr  error
	imported []byte
}

func (f *fakeLedger) CreateTransaction(_ context.Context, userID int64, tx client.Transaction) (client.Transaction, error) {
	if f.addErr != nil {
		return client.Transaction{}, f.addErr
	}
	f.userIDs = append(f.userIDs, userID)
	tx.ID = int64(len(f.txs) + 1)
	f.txs = append(f.txs, tx)
	return tx, nil
}

func (f *fakeLedger) ListTransactions(_ context.Context, _ int64, filter client.TransactionFilter) ([]client.Transaction, error) {
	f.filter = filter
	return f.txs, f.listErr
}

func (f *fakeLedger) SetBudget(_ context.Context, userID int64, b client.Budget) (client.Budget, error) {
	f.userIDs = append(f.userIDs, userID)
	f.budgets = append(f.budgets, b)
	return b, nil
}

func (f *fakeLedger) ListBudgets(context.Context, int64) ([]client.Budget, error) {
	return f.budgets, f.listErr
}

func (f *fakeLedger) GetReportSummary(_ context.Context, _ int64, from, to string) (client.Report, error) {
	if f.listErr != nil {
		return client.Report{}, f.listErr
	}
	return client.Report{From: from, To: to, Months: 1, Total: 75050, Categories: []client.CategorySummary{
		{Category: "food", Spent: 45050, HasBudget: true, Limit: 100000, Percent: 45.05},
		{Category: "taxi", Spent: 30000},
	}}, nil
}

func (f *fakeLedger) ExportTransactions(_ context.Context, userID int64, from, to string) ([]byte, error) {
	if f.listErr != nil {
		return nil, f.listErr
	}
	f.userIDs = append(f.userIDs, userID)
	return []byte("date,amount,category,description\n2025-09-10,450.50,food,lunch\n"), nil
}

func (f *fakeLedger) ImportTransactions(_ context.Context, userID int64, data []byte) (client.ImportResult, error) {
	if f.addErr != nil {
		return client.ImportResult{}, f.addErr
	}
	f.userIDs = append(f.userIDs, userID)
	f.imported = data
	return client.ImportResult{Total: 3, Imported: 2, Failed: 1, Errors: []client.ImportError{{Line: 3, Message: "invalid date"}}}, nil
}

var testSecret = []byte("test-secret-test-secret-test-secret")

const testUserID int64 = 7

func newRouter(l *fakeLedger) http.Handler {
	return NewRouter(l, &fakeAuth{}, testSecret)
}

// testToken — токен в том виде, в котором его выдаёт Auth.
func testToken(t *testing.T, userID int64) string {
	t.Helper()
	claims := jwt.RegisteredClaims{
		Subject:   strconv.FormatInt(userID, 10),
		ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
	}
	signed, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(testSecret)
	if err != nil {
		t.Fatalf("sign token: %v", err)
	}
	return signed
}

// doRequest отправляет запрос с токеном пользователя testUserID.
func doRequest(t *testing.T, h http.Handler, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+testToken(t, testUserID))
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	return w
}

// assertError проверяет, что ответ — ошибка в едином формате с нужным кодом.
func assertError(t *testing.T, w *httptest.ResponseRecorder, wantCode string) {
	t.Helper()
	var resp struct {
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
		t.Fatalf("decode error body: %v", err)
	}
	if resp.Error.Code != wantCode || resp.Error.Message == "" {
		t.Errorf("expected error code %q with message, got %+v", wantCode, resp.Error)
	}
}

func TestPing(t *testing.T) {
	w := doRequest(t, newRouter(&fakeLedger{}), http.MethodGet, "/ping", "")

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
		w := doRequest(t, newRouter(fake), http.MethodPost, "/api/budgets", `{"category":"food","limit":5000}`)

		if w.Code != http.StatusCreated {
			t.Errorf("expected status 201, got %d", w.Code)
		}
		if ct := w.Header().Get("Content-Type"); !strings.Contains(ct, "application/json") {
			t.Errorf("expected application/json, got %s", ct)
		}
		if len(fake.budgets) != 1 || fake.budgets[0].Limit != 500000 || fake.userIDs[0] != testUserID {
			t.Errorf("expected budget of token user with limit 500000 kopecks, got %+v", fake.budgets)
		}
	})

	t.Run("get budgets", func(t *testing.T) {
		fake := &fakeLedger{budgets: []client.Budget{{Category: "food", Limit: 500000}}}
		w := doRequest(t, newRouter(fake), http.MethodGet, "/api/budgets", "")

		if w.Code != http.StatusOK {
			t.Errorf("expected status 200, got %d", w.Code)
		}
		var resp []BudgetResponse
		if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
			t.Fatalf("failed to decode response: %v", err)
		}
		if len(resp) != 1 || resp[0].Category != "food" || resp[0].Limit != "5000.00" {
			t.Errorf("unexpected response body: %+v", resp)
		}
	})

	t.Run("create budget bad request", func(t *testing.T) {
		fake := &fakeLedger{}
		w := doRequest(t, newRouter(fake), http.MethodPost, "/api/budgets", `{"category":"","limit":-100}`)

		if w.Code != http.StatusBadRequest {
			t.Errorf("expected status 400, got %d", w.Code)
		}
		assertError(t, w, "validation_error")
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
		wantCode   string
	}{
		{
			name:       "create valid transaction",
			fake:       &fakeLedger{},
			body:       `{"amount":450,"category":"food","description":"lunch","date":"2025-09-10"}`,
			wantStatus: http.StatusCreated,
		},
		{
			name:       "budget exceeded",
			fake:       &fakeLedger{addErr: status.Error(codes.FailedPrecondition, "budget exceeded for category \"food\"")},
			body:       `{"amount":5000,"category":"food","description":"shopping","date":"2025-09-11"}`,
			wantStatus: http.StatusConflict,
			wantCode:   "conflict",
		},
		{
			name:       "bad json",
			fake:       &fakeLedger{},
			body:       `{"amount": -50, "category": "food"`,
			wantStatus: http.StatusBadRequest,
			wantCode:   "validation_error",
		},
		{
			name:       "negative amount",
			fake:       &fakeLedger{},
			body:       `{"amount":-50,"category":"food","date":"2025-09-10"}`,
			wantStatus: http.StatusBadRequest,
			wantCode:   "validation_error",
		},
		{
			name:       "missing date",
			fake:       &fakeLedger{},
			body:       `{"amount":450,"category":"food"}`,
			wantStatus: http.StatusBadRequest,
			wantCode:   "validation_error",
		},
		{
			name:       "too many decimal places",
			fake:       &fakeLedger{},
			body:       `{"amount":10.555,"category":"food","date":"2025-09-10"}`,
			wantStatus: http.StatusBadRequest,
			wantCode:   "validation_error",
		},
		{
			name:       "amount as text",
			fake:       &fakeLedger{},
			body:       `{"amount":"abc","category":"food","date":"2025-09-10"}`,
			wantStatus: http.StatusBadRequest,
			wantCode:   "validation_error",
		},
		{
			name:       "ledger validation error",
			fake:       &fakeLedger{addErr: status.Error(codes.InvalidArgument, "transaction amount is too large")},
			body:       `{"amount":450,"category":"food","date":"2025-09-10"}`,
			wantStatus: http.StatusBadRequest,
			wantCode:   "validation_error",
		},
		{
			name:       "blank category",
			fake:       &fakeLedger{},
			body:       `{"amount":450,"category":"  ","date":"2025-09-10"}`,
			wantStatus: http.StatusBadRequest,
			wantCode:   "validation_error",
		},
		{
			name:       "ledger unavailable",
			fake:       &fakeLedger{addErr: status.Error(codes.Unavailable, "connection refused")},
			body:       `{"amount":450,"category":"food","date":"2025-09-10"}`,
			wantStatus: http.StatusServiceUnavailable,
			wantCode:   "unavailable",
		},
		{
			name:       "ledger failure",
			fake:       &fakeLedger{addErr: status.Error(codes.Internal, "internal error")},
			body:       `{"amount":450,"category":"food","date":"2025-09-10"}`,
			wantStatus: http.StatusInternalServerError,
			wantCode:   "internal_error",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := doRequest(t, newRouter(tt.fake), http.MethodPost, "/api/transactions", tt.body)
			if w.Code != tt.wantStatus {
				t.Errorf("expected status %d, got %d", tt.wantStatus, w.Code)
			}
			if tt.wantCode != "" {
				assertError(t, w, tt.wantCode)
			}
		})
	}

	t.Run("generated id is returned", func(t *testing.T) {
		w := doRequest(t, newRouter(&fakeLedger{}), http.MethodPost, "/api/transactions",
			`{"amount":450,"category":"food","date":"2025-09-10"}`)

		var resp TransactionResponse
		if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
			t.Fatalf("failed to decode response: %v", err)
		}
		if resp.ID == 0 {
			t.Errorf("expected generated ID, got 0")
		}
		if resp.Amount != "450.00" {
			t.Errorf("expected amount 450.00, got %s", resp.Amount)
		}
	})

	t.Run("get transactions", func(t *testing.T) {
		fake := &fakeLedger{txs: []client.Transaction{{ID: 1, Amount: 45000, Category: "food", Date: "2025-09-10"}}}
		w := doRequest(t, newRouter(fake), http.MethodGet, "/api/transactions", "")

		if w.Code != http.StatusOK {
			t.Errorf("expected status 200, got %d", w.Code)
		}
		var resp []TransactionResponse
		if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
			t.Fatalf("failed to decode response: %v", err)
		}
		if len(resp) != 1 || resp[0].Amount != "450.00" || resp[0].Category != "food" {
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
		{"bad date", "?from=2025-09-01&to=30.09.2025", http.StatusBadRequest},
		{"from after to", "?from=2025-09-30&to=2025-09-01", http.StatusBadRequest},
		{"one day", "?from=2025-09-10&to=2025-09-10", http.StatusOK},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := doRequest(t, newRouter(&fakeLedger{}), http.MethodGet, "/api/reports/summary"+tt.query, "")
			if w.Code != tt.wantStatus {
				t.Errorf("expected status %d, got %d", tt.wantStatus, w.Code)
			}
			if tt.wantStatus == http.StatusBadRequest {
				assertError(t, w, "validation_error")
			}
		})
	}
}

func TestReportSummaryFormat(t *testing.T) {
	w := doRequest(t, newRouter(&fakeLedger{}), http.MethodGet, "/api/reports/summary?from=2025-09-01&to=2025-09-30", "")

	want := `{"from":"2025-09-01","to":"2025-09-30","months":1,"categories":[` +
		`{"category":"food","spent":450.50,"limit":1000.00,"percent":45.05},` +
		`{"category":"taxi","spent":300.00}],"total":750.50}`
	if body := strings.TrimSpace(w.Body.String()); body != want {
		t.Errorf("unexpected body: %s", body)
	}
}

func TestRouteErrors(t *testing.T) {
	tests := []struct {
		name       string
		method     string
		path       string
		wantStatus int
		wantCode   string
		wantAllow  string
	}{
		{"unknown path", http.MethodGet, "/api/unknown", http.StatusNotFound, "not_found", ""},
		{"unknown nested path", http.MethodPost, "/api/budgets/food", http.StatusNotFound, "not_found", ""},
		{"wrong method on collection", http.MethodDelete, "/api/budgets", http.StatusMethodNotAllowed, "method_not_allowed", "GET, HEAD, POST"},
		{"wrong method on ping", http.MethodPost, "/ping", http.StatusMethodNotAllowed, "method_not_allowed", "GET, HEAD"},
		{"wrong method on report", http.MethodPut, "/api/reports/summary", http.StatusMethodNotAllowed, "method_not_allowed", "GET, HEAD"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := doRequest(t, newRouter(&fakeLedger{}), tt.method, tt.path, "")

			if w.Code != tt.wantStatus {
				t.Errorf("expected status %d, got %d", tt.wantStatus, w.Code)
			}
			if ct := w.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
				t.Errorf("expected application/json, got %q", ct)
			}
			if allow := w.Header().Get("Allow"); allow != tt.wantAllow {
				t.Errorf("expected Allow %q, got %q", tt.wantAllow, allow)
			}
			assertError(t, w, tt.wantCode)
		})
	}
}

func TestInternalErrorIsHidden(t *testing.T) {
	w := doRequest(t, newRouter(&fakeLedger{addErr: status.Error(codes.Unavailable, "dial tcp ledger:9090: connection refused")}), http.MethodPost,
		"/api/transactions", `{"amount":450,"category":"food","date":"2025-09-10"}`)

	if strings.Contains(w.Body.String(), "connection refused") {
		t.Errorf("internal error details leaked: %s", w.Body.String())
	}
}

func TestListErrors(t *testing.T) {
	fake := &fakeLedger{listErr: errors.New("unexpected")}
	for _, path := range []string{"/api/transactions", "/api/budgets", "/api/reports/summary?from=2025-09-01&to=2025-09-30"} {
		t.Run(path, func(t *testing.T) {
			w := doRequest(t, newRouter(fake), http.MethodGet, path, "")
			if w.Code != http.StatusInternalServerError {
				t.Errorf("expected status 500, got %d", w.Code)
			}
			assertError(t, w, "internal_error")
		})
	}
}

func TestBodyTooLarge(t *testing.T) {
	body := `{"category":"food","limit":100,"x":"` + strings.Repeat("a", maxBodySize) + `"}`
	w := doRequest(t, newRouter(&fakeLedger{}), http.MethodPost, "/api/budgets", body)

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected status 400, got %d", w.Code)
	}
	assertError(t, w, "validation_error")
}

func TestExportTransactions(t *testing.T) {
	fake := &fakeLedger{}
	w := doRequest(t, newRouter(fake), http.MethodGet, "/api/transactions/export.csv?from=2025-09-01&to=2025-09-30", "")

	if w.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", w.Code)
	}
	if ct := w.Header().Get("Content-Type"); ct != "text/csv; charset=utf-8" {
		t.Errorf("unexpected Content-Type %q", ct)
	}
	if cd := w.Header().Get("Content-Disposition"); cd != `attachment; filename="transactions_2025-09-01_2025-09-30.csv"` {
		t.Errorf("unexpected Content-Disposition %q", cd)
	}
	if body := w.Body.String(); body != "date,amount,category,description\n2025-09-10,450.50,food,lunch\n" {
		t.Errorf("unexpected body %q", body)
	}
	if len(fake.userIDs) != 1 || fake.userIDs[0] != testUserID {
		t.Errorf("expected export for default user, got %v", fake.userIDs)
	}
}

func TestExportTransactionsErrors(t *testing.T) {
	tests := []struct {
		name       string
		query      string
		fake       *fakeLedger
		wantStatus int
		wantCode   string
	}{
		{"no period", "", &fakeLedger{}, http.StatusBadRequest, "validation_error"},
		{"from after to", "?from=2025-09-30&to=2025-09-01", &fakeLedger{}, http.StatusBadRequest, "validation_error"},
		{"ledger unavailable", "?from=2025-09-01&to=2025-09-30",
			&fakeLedger{listErr: status.Error(codes.Unavailable, "connection refused")}, http.StatusServiceUnavailable, "unavailable"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := doRequest(t, newRouter(tt.fake), http.MethodGet, "/api/transactions/export.csv"+tt.query, "")
			if w.Code != tt.wantStatus {
				t.Errorf("expected status %d, got %d", tt.wantStatus, w.Code)
			}
			assertError(t, w, tt.wantCode)
		})
	}
}

func TestListTransactionsFilters(t *testing.T) {
	tests := []struct {
		name       string
		query      string
		wantStatus int
		wantFilter client.TransactionFilter
	}{
		{"no filters", "", http.StatusOK, client.TransactionFilter{}},
		{"all filters", "?from=2025-09-01&to=2025-09-30&category=Food", http.StatusOK,
			client.TransactionFilter{From: "2025-09-01", To: "2025-09-30", Category: "Food"}},
		{"only from", "?from=2025-09-01", http.StatusOK, client.TransactionFilter{From: "2025-09-01"}},
		{"only category", "?category=taxi", http.StatusOK, client.TransactionFilter{Category: "taxi"}},
		{"bad from", "?from=01.09.2025", http.StatusBadRequest, client.TransactionFilter{}},
		{"bad to", "?to=2025-02-30", http.StatusBadRequest, client.TransactionFilter{}},
		{"from after to", "?from=2025-09-30&to=2025-09-01", http.StatusBadRequest, client.TransactionFilter{}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fake := &fakeLedger{}
			w := doRequest(t, newRouter(fake), http.MethodGet, "/api/transactions"+tt.query, "")

			if w.Code != tt.wantStatus {
				t.Fatalf("expected status %d, got %d", tt.wantStatus, w.Code)
			}
			if tt.wantStatus == http.StatusBadRequest {
				assertError(t, w, "validation_error")
				return
			}
			if fake.filter != tt.wantFilter {
				t.Errorf("expected filter %+v, got %+v", tt.wantFilter, fake.filter)
			}
		})
	}
}

func TestProtectedRoutes(t *testing.T) {
	routes := []struct {
		method string
		path   string
		body   string
	}{
		{http.MethodPost, "/api/transactions", `{"amount":450,"category":"food","date":"2025-09-10"}`},
		{http.MethodGet, "/api/transactions", ""},
		{http.MethodGet, "/api/transactions/export.csv?from=2025-09-01&to=2025-09-30", ""},
		{http.MethodPost, "/api/transactions/import", ""},
		{http.MethodPost, "/api/budgets", `{"category":"food","limit":5000}`},
		{http.MethodGet, "/api/budgets", ""},
		{http.MethodGet, "/api/reports/summary?from=2025-09-01&to=2025-09-30", ""},
	}

	for _, rt := range routes {
		t.Run(rt.method+" "+rt.path, func(t *testing.T) {
			fake := &fakeLedger{}
			req := httptest.NewRequest(rt.method, rt.path, strings.NewReader(rt.body))
			w := httptest.NewRecorder()
			newRouter(fake).ServeHTTP(w, req)

			if w.Code != http.StatusUnauthorized {
				t.Errorf("expected status 401 without token, got %d", w.Code)
			}
			assertError(t, w, "unauthorized")
			if len(fake.userIDs) != 0 || len(fake.budgets) != 0 || len(fake.txs) != 0 {
				t.Error("ledger must not be called without token")
			}
		})
	}
}

func TestPublicRoutesWithoutToken(t *testing.T) {
	tests := []struct {
		method     string
		path       string
		body       string
		wantStatus int
	}{
		{http.MethodGet, "/ping", "", http.StatusOK},
		{http.MethodPost, "/api/auth/register", `{"email":"user@mail.ru","password":"secret123"}`, http.StatusCreated},
		{http.MethodPost, "/api/auth/login", `{"email":"user@mail.ru","password":"secret123"}`, http.StatusOK},
		{http.MethodGet, "/api/unknown", "", http.StatusNotFound},
		{http.MethodDelete, "/api/budgets", "", http.StatusMethodNotAllowed},
	}

	for _, tt := range tests {
		t.Run(tt.method+" "+tt.path, func(t *testing.T) {
			req := httptest.NewRequest(tt.method, tt.path, strings.NewReader(tt.body))
			w := httptest.NewRecorder()
			newRouter(&fakeLedger{}).ServeHTTP(w, req)

			if w.Code != tt.wantStatus {
				t.Errorf("expected status %d, got %d", tt.wantStatus, w.Code)
			}
		})
	}
}

func TestUserIDComesFromToken(t *testing.T) {
	fake := &fakeLedger{}
	req := httptest.NewRequest(http.MethodPost, "/api/budgets", strings.NewReader(`{"category":"food","limit":5000}`))
	req.Header.Set("Authorization", "Bearer "+testToken(t, 42))
	w := httptest.NewRecorder()
	newRouter(fake).ServeHTTP(w, req)

	if w.Code != http.StatusCreated {
		t.Fatalf("expected status 201, got %d", w.Code)
	}
	if len(fake.userIDs) != 1 || fake.userIDs[0] != 42 {
		t.Errorf("expected request on behalf of user 42, got %v", fake.userIDs)
	}
}
