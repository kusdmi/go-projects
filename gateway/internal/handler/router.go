package handler

import (
	"net/http"

	"example.com/finance/gateway/internal/middleware"
)

func NewRouter(l Ledger) http.Handler {
	h := NewHandler(l)
	mux := http.NewServeMux()

	mux.HandleFunc("/", NotFound)
	mux.HandleFunc("GET /ping", Ping)
	mux.HandleFunc("POST /api/transactions", h.CreateTransaction)
	mux.HandleFunc("GET /api/transactions", h.ListTransactions)
	mux.HandleFunc("POST /api/budgets", h.CreateBudget)
	mux.HandleFunc("GET /api/budgets", h.ListBudgets)
	mux.HandleFunc("GET /api/reports/summary", h.GetReportSummary)

	return middleware.Logging(middleware.Recover(mux))
}
