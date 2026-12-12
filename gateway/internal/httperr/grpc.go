package httperr

import (
	"log/slog"
	"net/http"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// FromGRPCCode возвращает HTTP-статус и код ошибки для кода gRPC.
// FailedPrecondition Ledger возвращает, когда транзакция превышает бюджет.
func FromGRPCCode(c codes.Code) (int, string) {
	switch c {
	case codes.InvalidArgument:
		return http.StatusBadRequest, CodeValidation
	case codes.Unauthenticated:
		return http.StatusUnauthorized, CodeUnauthorized
	case codes.NotFound:
		return http.StatusNotFound, CodeNotFound
	case codes.AlreadyExists:
		return http.StatusConflict, CodeAlreadyExists
	case codes.FailedPrecondition:
		return http.StatusConflict, CodeConflict
	default:
		return http.StatusInternalServerError, CodeInternal
	}
}

// WriteGRPC отвечает клиенту ошибкой gRPC-вызова. Для 500 текст ошибки
// пишется только в лог, клиент получает общее сообщение.
func WriteGRPC(w http.ResponseWriter, r *http.Request, err error) {
	st := status.Convert(err)
	httpStatus, code := FromGRPCCode(st.Code())
	if httpStatus == http.StatusInternalServerError {
		slog.ErrorContext(r.Context(), "grpc call failed",
			"method", r.Method, "path", r.URL.Path, "code", st.Code().String(), "err", st.Message())
		Internal(w)
		return
	}
	Write(w, httpStatus, code, st.Message())
}
