package handler

import (
	"net/http"

	"example.com/finance/gateway/internal/httperr"
	"example.com/finance/gateway/internal/middleware"
)

// NewRouter собирает маршруты Gateway. Всё под /api, кроме регистрации и входа,
// требует JWT, подписанный jwtSecret.
func NewRouter(l Ledger, a Auth, jwtSecret []byte) http.Handler {
	h := NewHandler(l, a)
	mux := http.NewServeMux()

	mux.HandleFunc("GET /ping", Ping)
	mux.HandleFunc("POST /api/auth/register", h.Register)
	mux.HandleFunc("POST /api/auth/login", h.Login)

	// JWT навешиваем на каждый маршрут, а не на весь mux: так неизвестный путь
	// и неподходящий метод отвечают 404 и 405, а не 401.
	requireAuth := middleware.JWT(jwtSecret)
	protected := func(pattern string, fn http.HandlerFunc) {
		mux.Handle(pattern, requireAuth(fn))
	}
	protected("POST /api/transactions", h.CreateTransaction)
	protected("GET /api/transactions", h.ListTransactions)
	protected("GET /api/transactions/export.csv", h.ExportTransactions)
	protected("POST /api/transactions/import", h.ImportTransactions)
	protected("POST /api/budgets", h.CreateBudget)
	protected("GET /api/budgets", h.ListBudgets)
	protected("GET /api/reports/summary", h.GetReportSummary)

	return middleware.Logging(middleware.Recover(routeErrors(mux)))
}

// routeErrors отдаёт 404 и 405 самого ServeMux в едином JSON-формате.
// Если запрос не совпал ни с одним маршрутом, mux.Handler возвращает пустой pattern
// и свой обработчик ошибки. Его ответ снимаем без записи клиенту: по статусу понятно,
// неизвестный это путь или неподходящий метод, а в Allow — какие методы разрешены.
func routeErrors(mux *http.ServeMux) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		muxHandler, pattern := mux.Handler(r)
		if pattern != "" {
			mux.ServeHTTP(w, r)
			return
		}

		probe := &probeWriter{header: http.Header{}}
		muxHandler.ServeHTTP(probe, r)
		switch probe.status {
		case http.StatusNotFound:
			httperr.Write(w, http.StatusNotFound, httperr.CodeNotFound, "route not found")
		case http.StatusMethodNotAllowed:
			w.Header().Set("Allow", probe.header.Get("Allow"))
			httperr.Write(w, http.StatusMethodNotAllowed, httperr.CodeMethodNotAllowed, "method not allowed")
		default:
			mux.ServeHTTP(w, r)
		}
	})
}

// probeWriter запоминает статус и заголовки ответа, тело отбрасывает.
type probeWriter struct {
	header http.Header
	status int
}

func (p *probeWriter) Header() http.Header {
	return p.header
}

func (p *probeWriter) Write(b []byte) (int, error) {
	if p.status == 0 {
		p.status = http.StatusOK
	}
	return len(b), nil
}

func (p *probeWriter) WriteHeader(status int) {
	if p.status == 0 {
		p.status = status
	}
}
