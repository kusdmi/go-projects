// Package httperr отвечает за единый формат ошибок Gateway:
// {"error": {"code": "validation_error", "message": "amount must be positive"}}.
package httperr

import (
	"encoding/json"
	"net/http"
)

const (
	CodeValidation       = "validation_error"
	CodeUnauthorized     = "unauthorized"
	CodeNotFound         = "not_found"
	CodeMethodNotAllowed = "method_not_allowed"
	CodeAlreadyExists    = "already_exists"
	CodeConflict         = "conflict"
	CodeUnavailable      = "unavailable"
	CodeTimeout          = "timeout"
	CodeInternal         = "internal_error"
)

type response struct {
	Error body `json:"error"`
}

type body struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// Write отправляет ошибку в едином формате.
func Write(w http.ResponseWriter, status int, code, message string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(response{Error: body{Code: code, Message: message}})
}

func Validation(w http.ResponseWriter, message string) {
	Write(w, http.StatusBadRequest, CodeValidation, message)
}

func Internal(w http.ResponseWriter) {
	Write(w, http.StatusInternalServerError, CodeInternal, "internal server error")
}
