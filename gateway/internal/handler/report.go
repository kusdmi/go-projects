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
	if msg := checkDates(from, to); msg != "" {
		httperr.Validation(w, msg)
		return "", "", false
	}
	return from, to, true
}

// checkDates проверяет необязательные даты периода: формат YYYY-MM-DD и from <= to, если заданы обе.
// Возвращает текст ошибки для клиента или пустую строку.
func checkDates(from, to string) string {
	var start, end time.Time
	var err error
	if from != "" {
		if start, err = time.Parse(time.DateOnly, from); err != nil {
			return "from must be in YYYY-MM-DD format"
		}
	}
	if to != "" {
		if end, err = time.Parse(time.DateOnly, to); err != nil {
			return "to must be in YYYY-MM-DD format"
		}
	}
	if from != "" && to != "" && start.After(end) {
		return "from must not be after to"
	}
	return ""
}
