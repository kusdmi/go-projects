package handler

import (
	"net/http"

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

func (h *Handler) ListTransactions(w http.ResponseWriter, r *http.Request) {
	txs, err := h.ledger.ListTransactions(r.Context(), userID(r))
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
