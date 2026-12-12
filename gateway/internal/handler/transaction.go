package handler

import (
	"fmt"
	"net/http"

	"example.com/finance/gateway/internal/client"
	"example.com/finance/gateway/internal/httperr"
)

func (h *Handler) CreateTransaction(w http.ResponseWriter, r *http.Request) {
	var req CreateTransactionRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	tx, err := req.toClient()
	if err != nil {
		httperr.Validation(w, err.Error())
		return
	}

	saved, err := h.ledger.CreateTransaction(r.Context(), userID(r), tx)
	if err != nil {
		httperr.WriteGRPC(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, newTransactionResponse(saved))
}

// ListTransactions отдаёт транзакции, новые сверху. Фильтры from, to и category необязательны.
func (h *Handler) ListTransactions(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	filter := client.TransactionFilter{From: q.Get("from"), To: q.Get("to"), Category: q.Get("category")}
	if msg := checkDates(filter.From, filter.To); msg != "" {
		httperr.Validation(w, msg)
		return
	}

	txs, err := h.ledger.ListTransactions(r.Context(), userID(r), filter)
	if err != nil {
		httperr.WriteGRPC(w, r, err)
		return
	}

	res := make([]TransactionResponse, 0, len(txs))
	for _, tx := range txs {
		res = append(res, newTransactionResponse(tx))
	}
	writeJSON(w, http.StatusOK, res)
}

// ExportTransactions отдаёт транзакции за период файлом CSV.
func (h *Handler) ExportTransactions(w http.ResponseWriter, r *http.Request) {
	from, to, ok := period(w, r)
	if !ok {
		return
	}

	data, err := h.ledger.ExportTransactions(r.Context(), userID(r), from, to)
	if err != nil {
		httperr.WriteGRPC(w, r, err)
		return
	}

	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="transactions_%s_%s.csv"`, from, to))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}
