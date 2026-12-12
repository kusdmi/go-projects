package handler

import (
	"net/http"

	"example.com/finance/gateway/internal/httperr"
)

func (h *Handler) CreateBudget(w http.ResponseWriter, r *http.Request) {
	var req CreateBudgetRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	b, err := req.toClient()
	if err != nil {
		httperr.Validation(w, err.Error())
		return
	}

	saved, err := h.ledger.SetBudget(r.Context(), userID(r), b)
	if err != nil {
		httperr.WriteGRPC(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, newBudgetResponse(saved))
}

func (h *Handler) ListBudgets(w http.ResponseWriter, r *http.Request) {
	budgets, err := h.ledger.ListBudgets(r.Context(), userID(r))
	if err != nil {
		httperr.WriteGRPC(w, r, err)
		return
	}

	res := make([]BudgetResponse, 0, len(budgets))
	for _, b := range budgets {
		res = append(res, newBudgetResponse(b))
	}
	writeJSON(w, http.StatusOK, res)
}
