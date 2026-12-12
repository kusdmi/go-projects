package handler

import (
	"encoding/json"
	"net/http"

	"example.com/finance/gateway/internal/httperr"
)

func (h *Handler) GetReportSummary(w http.ResponseWriter, r *http.Request) {
	from := r.URL.Query().Get("from")
	to := r.URL.Query().Get("to")
	if from == "" || to == "" {
		httperr.Validation(w, "from and to query parameters are required")
		return
	}
	if !isDate(from) || !isDate(to) {
		httperr.Validation(w, "from and to must be in YYYY-MM-DD format")
		return
	}

	summary, err := h.ledger.GetReportSummary(r.Context(), userID(r), from, to)
	if err != nil {
		httperr.WriteGRPC(w, r, err)
		return
	}

	res := make(map[string]json.Number, len(summary))
	for category, total := range summary {
		res[category] = amountJSON(total)
	}
	writeJSON(w, http.StatusOK, res)
}
