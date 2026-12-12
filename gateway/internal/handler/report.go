package handler

import (
	"net/http"
	"time"

	"example.com/finance/gateway/internal/httperr"
)

func (h *Handler) GetReportSummary(w http.ResponseWriter, r *http.Request) {
	from, to, ok := period(w, r)
	if !ok {
		return
	}

	report, err := h.ledger.GetReportSummary(r.Context(), userID(r), from, to)
	if err != nil {
		httperr.WriteGRPC(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, newReportResponse(report))
}

// period читает обязательные параметры from и to (YYYY-MM-DD, from <= to).
// При ошибке ответ клиенту уже отправлен.
func period(w http.ResponseWriter, r *http.Request) (from, to string, ok bool) {
	from = r.URL.Query().Get("from")
	to = r.URL.Query().Get("to")
	if from == "" || to == "" {
		httperr.Validation(w, "from and to query parameters are required")
		return "", "", false
	}
	start, err1 := time.Parse(time.DateOnly, from)
	end, err2 := time.Parse(time.DateOnly, to)
	if err1 != nil || err2 != nil {
		httperr.Validation(w, "from and to must be in YYYY-MM-DD format")
		return "", "", false
	}
	if start.After(end) {
		httperr.Validation(w, "from must not be after to")
		return "", "", false
	}
	return from, to, true
}
