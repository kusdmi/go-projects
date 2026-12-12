// Package handler — HTTP-хендлеры Gateway: разбирают и проверяют запрос, вызывают Ledger и Auth по gRPC
// и отдают ответ в JSON.
package handler

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"example.com/finance/gateway/internal/client"
	"example.com/finance/gateway/internal/httperr"
	"example.com/finance/gateway/internal/middleware"
)

// Ledger — операции сервиса Ledger, которые нужны HTTP-хендлерам.
type Ledger interface {
	CreateTransaction(ctx context.Context, userID int64, tx client.Transaction) (client.Transaction, error)
	ListTransactions(ctx context.Context, userID int64, f client.TransactionFilter) ([]client.Transaction, error)
	SetBudget(ctx context.Context, userID int64, b client.Budget) (client.Budget, error)
	ListBudgets(ctx context.Context, userID int64) ([]client.Budget, error)
	GetReportSummary(ctx context.Context, userID int64, from, to string) (client.Report, error)
	ExportTransactions(ctx context.Context, userID int64, from, to string) ([]byte, error)
	ImportTransactions(ctx context.Context, userID int64, data []byte) (client.ImportResult, error)
}

// Auth — операции сервиса Auth, которые нужны HTTP-хендлерам.
type Auth interface {
	Register(ctx context.Context, email, password string) (client.User, error)
	Login(ctx context.Context, email, password string) (string, error)
}

// userID берёт id пользователя, который положил в контекст middleware.JWT. Если маршрут
// по ошибке не защищён, вернётся 0, и Ledger отклонит запрос как невалидный.
func userID(r *http.Request) int64 {
	id, _ := middleware.UserID(r.Context())
	return id
}

const maxBodySize = 1 << 20

type Handler struct {
	ledger Ledger
	auth   Auth
}

func NewHandler(l Ledger, a Auth) *Handler {
	return &Handler{ledger: l, auth: a}
}

func Ping(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if v != nil {
		_ = json.NewEncoder(w).Encode(v)
	}
}

// decodeJSON читает тело запроса в v. При ошибке ответ клиенту уже отправлен.
func decodeJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, maxBodySize)
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			httperr.Validation(w, "request body is too large")
			return false
		}
		httperr.Validation(w, "invalid JSON")
		return false
	}
	return true
}
