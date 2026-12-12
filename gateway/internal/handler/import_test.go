package handler

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const importCSV = "date,amount,category,description\n2025-09-10,450.50,food,lunch\n"

// importRequest собирает multipart-запрос с файлом в поле field и токеном пользователя testUserID.
func importRequest(t *testing.T, field string, content []byte) *http.Request {
	t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	fw, err := mw.CreateFormFile(field, "transactions.csv")
	if err != nil {
		t.Fatalf("create form file: %v", err)
	}
	if _, err := fw.Write(content); err != nil {
		t.Fatalf("write form file: %v", err)
	}
	if err := mw.Close(); err != nil {
		t.Fatalf("close multipart writer: %v", err)
	}

	req := httptest.NewRequest(http.MethodPost, "/api/transactions/import", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+testToken(t, testUserID))
	return req
}

func TestImportTransactions(t *testing.T) {
	fake := &fakeLedger{}
	w := httptest.NewRecorder()
	newRouter(fake).ServeHTTP(w, importRequest(t, "file", []byte(importCSV)))

	if w.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", w.Code, w.Body)
	}
	if string(fake.imported) != importCSV {
		t.Errorf("expected file to be passed to ledger as is, got %q", fake.imported)
	}
	if len(fake.userIDs) != 1 || fake.userIDs[0] != testUserID {
		t.Errorf("expected import for user from token, got %v", fake.userIDs)
	}

	var got map[string]any
	if err := json.NewDecoder(w.Body).Decode(&got); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	want := map[string]any{
		"total":    3.0,
		"imported": 2.0,
		"failed":   1.0,
		"errors":   []any{map[string]any{"line": 3.0, "error": "invalid date"}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestImportTransactionsErrors(t *testing.T) {
	tests := []struct {
		name       string
		req        func(t *testing.T) *http.Request
		fake       *fakeLedger
		wantStatus int
		wantCode   string
	}{
		{
			name:       "not multipart",
			req:        func(t *testing.T) *http.Request { return jsonRequest(t, `{"file":"x"}`) },
			fake:       &fakeLedger{},
			wantStatus: http.StatusBadRequest,
			wantCode:   "validation_error",
		},
		{
			name:       "no file field",
			req:        func(t *testing.T) *http.Request { return importRequest(t, "csv", []byte(importCSV)) },
			fake:       &fakeLedger{},
			wantStatus: http.StatusBadRequest,
			wantCode:   "validation_error",
		},
		{
			name: "file too large",
			req: func(t *testing.T) *http.Request {
				return importRequest(t, "file", bytes.Repeat([]byte("a"), maxImportSize+1))
			},
			fake:       &fakeLedger{},
			wantStatus: http.StatusBadRequest,
			wantCode:   "validation_error",
		},
		{
			name: "body much larger than limit",
			req: func(t *testing.T) *http.Request {
				return importRequest(t, "file", bytes.Repeat([]byte("a"), 2*maxImportSize))
			},
			fake:       &fakeLedger{},
			wantStatus: http.StatusBadRequest,
			wantCode:   "validation_error",
		},
		{
			name:       "invalid csv header",
			req:        func(t *testing.T) *http.Request { return importRequest(t, "file", []byte("a,b\n")) },
			fake:       &fakeLedger{addErr: status.Error(codes.InvalidArgument, "csv header must be date,amount,category,description")},
			wantStatus: http.StatusBadRequest,
			wantCode:   "validation_error",
		},
		{
			name:       "ledger internal error",
			req:        func(t *testing.T) *http.Request { return importRequest(t, "file", []byte(importCSV)) },
			fake:       &fakeLedger{addErr: status.Error(codes.Internal, "internal error")},
			wantStatus: http.StatusInternalServerError,
			wantCode:   "internal_error",
		},
		{
			name:       "ledger unavailable",
			req:        func(t *testing.T) *http.Request { return importRequest(t, "file", []byte(importCSV)) },
			fake:       &fakeLedger{addErr: status.Error(codes.Unavailable, "connection refused")},
			wantStatus: http.StatusServiceUnavailable,
			wantCode:   "unavailable",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			newRouter(tt.fake).ServeHTTP(w, tt.req(t))

			if w.Code != tt.wantStatus {
				t.Errorf("expected status %d, got %d", tt.wantStatus, w.Code)
			}
			assertError(t, w, tt.wantCode)
		})
	}
}

func TestImportTransactionsTooLargeMessage(t *testing.T) {
	w := httptest.NewRecorder()
	newRouter(&fakeLedger{}).ServeHTTP(w, importRequest(t, "file", bytes.Repeat([]byte("a"), maxImportSize+1)))

	if !strings.Contains(w.Body.String(), "file is too large") {
		t.Errorf("expected message about file size, got %s", w.Body)
	}
}

func jsonRequest(t *testing.T, body string) *http.Request {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/api/transactions/import", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+testToken(t, testUserID))
	return req
}
