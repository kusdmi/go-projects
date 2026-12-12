package handler

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"example.com/finance/gateway/internal/httperr"
	"example.com/finance/ledger"
)

// Ledger — операции сервиса Ledger, которые нужны HTTP-хендлерам.
type Ledger interface {
	AddTransaction(ctx context.Context, tx *ledger.Transaction) error
	ListTransactions(ctx context.Context, userID int64) ([]ledger.Transaction, error)
	SetBudget(ctx context.Context, b ledger.Budget) (ledger.Budget, error)
	ListBudgets(ctx context.Context, userID int64) ([]ledger.Budget, error)
	GetReportSummary(ctx context.Context, userID int64, from, to string) (map[string]int64, error)
}

// Пока в Gateway нет авторизации, все запросы выполняются от одного пользователя.
// Когда появится JWT, user_id будет браться из токена.
const defaultUserID int64 = 1

func userID(*http.Request) int64 {
	return defaultUserID
}

type Handler struct {
	ledger Ledger
}

func NewHandler(l Ledger) *Handler {
	return &Handler{ledger: l}
}

func writeJSON(w http.ResponseWriter, status int, v interface{}) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if v != nil {
		_ = json.NewEncoder(w).Encode(v)
	}
}

func Ping(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func NotFound(w http.ResponseWriter, r *http.Request) {
	httperr.Write(w, http.StatusNotFound, httperr.CodeNotFound, "route not found")
}

func (h *Handler) CreateTransaction(w http.ResponseWriter, r *http.Request) {
	var req CreateTransactionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httperr.Validation(w, "invalid JSON")
		return
	}

	tx, err := req.ToDomain()
	if err != nil {
		httperr.Validation(w, err.Error())
		return
	}
	tx.UserID = userID(r)
	if err := tx.Validate(); err != nil {
		httperr.Validation(w, err.Error())
		return
	}

	if err := h.ledger.AddTransaction(r.Context(), &tx); err != nil {
		if errors.Is(err, ledger.ErrBudgetExceeded) {
			httperr.Write(w, http.StatusConflict, httperr.CodeConflict, err.Error())
			return
		}
		slog.ErrorContext(r.Context(), "create transaction", "err", err)
		httperr.Internal(w)
		return
	}

	writeJSON(w, http.StatusCreated, FromDomainTransaction(tx))
}

func (h *Handler) ListTransactions(w http.ResponseWriter, r *http.Request) {
	txs, err := h.ledger.ListTransactions(r.Context(), userID(r))
	if err != nil {
		slog.ErrorContext(r.Context(), "list transactions", "err", err)
		httperr.Internal(w)
		return
	}

	res := make([]TransactionResponse, 0, len(txs))
	for _, tx := range txs {
		res = append(res, FromDomainTransaction(tx))
	}
	writeJSON(w, http.StatusOK, res)
}

func (h *Handler) CreateBudget(w http.ResponseWriter, r *http.Request) {
	var req CreateBudgetRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httperr.Validation(w, "invalid JSON")
		return
	}

	b, err := req.ToDomain()
	if err != nil {
		httperr.Validation(w, err.Error())
		return
	}
	b.UserID = userID(r)
	if err := b.Validate(); err != nil {
		httperr.Validation(w, err.Error())
		return
	}

	saved, err := h.ledger.SetBudget(r.Context(), b)
	if err != nil {
		slog.ErrorContext(r.Context(), "set budget", "err", err)
		httperr.Internal(w)
		return
	}

	writeJSON(w, http.StatusCreated, FromDomainBudget(saved))
}

func (h *Handler) ListBudgets(w http.ResponseWriter, r *http.Request) {
	bs, err := h.ledger.ListBudgets(r.Context(), userID(r))
	if err != nil {
		slog.ErrorContext(r.Context(), "list budgets", "err", err)
		httperr.Internal(w)
		return
	}

	res := make([]BudgetResponse, 0, len(bs))
	for _, b := range bs {
		res = append(res, FromDomainBudget(b))
	}
	writeJSON(w, http.StatusOK, res)
}

func (h *Handler) GetReportSummary(w http.ResponseWriter, r *http.Request) {
	from := r.URL.Query().Get("from")
	to := r.URL.Query().Get("to")
	if from == "" || to == "" {
		httperr.Validation(w, "from and to query parameters are required")
		return
	}

	summary, err := h.ledger.GetReportSummary(r.Context(), userID(r), from, to)
	if err != nil {
		slog.ErrorContext(r.Context(), "report summary", "err", err)
		httperr.Internal(w)
		return
	}

	res := make(map[string]json.Number, len(summary))
	for category, total := range summary {
		res[category] = amountJSON(total)
	}
	writeJSON(w, http.StatusOK, res)
}
