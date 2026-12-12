package middleware

import (
	"log/slog"
	"net/http"
	"runtime/debug"

	"example.com/finance/gateway/internal/httperr"
)

// Recover отвечает 500 в едином формате, если хендлер запаниковал, и пишет стек в лог.
func Recover(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if p := recover(); p != nil {
				if p == http.ErrAbortHandler {
					panic(p)
				}
				slog.ErrorContext(r.Context(), "panic in http handler",
					"method", r.Method, "path", r.URL.Path, "panic", p, "stack", string(debug.Stack()))
				httperr.Internal(w)
			}
		}()
		next.ServeHTTP(w, r)
	})
}
