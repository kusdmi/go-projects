package httperr

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestFromGRPCCode(t *testing.T) {
	tests := []struct {
		code       codes.Code
		wantStatus int
		wantCode   string
	}{
		{codes.InvalidArgument, http.StatusBadRequest, CodeValidation},
		{codes.Unauthenticated, http.StatusUnauthorized, CodeUnauthorized},
		{codes.NotFound, http.StatusNotFound, CodeNotFound},
		{codes.AlreadyExists, http.StatusConflict, CodeAlreadyExists},
		{codes.FailedPrecondition, http.StatusConflict, CodeConflict},
		{codes.Internal, http.StatusInternalServerError, CodeInternal},
		{codes.Unavailable, http.StatusServiceUnavailable, CodeUnavailable},
		{codes.DeadlineExceeded, http.StatusGatewayTimeout, CodeTimeout},
		{codes.Canceled, http.StatusInternalServerError, CodeInternal},
		{codes.Unknown, http.StatusInternalServerError, CodeInternal},
	}

	for _, tt := range tests {
		t.Run(tt.code.String(), func(t *testing.T) {
			gotStatus, gotCode := FromGRPCCode(tt.code)
			if gotStatus != tt.wantStatus || gotCode != tt.wantCode {
				t.Errorf("FromGRPCCode(%v) = %d %q, want %d %q", tt.code, gotStatus, gotCode, tt.wantStatus, tt.wantCode)
			}
		})
	}
}

func TestWriteGRPC(t *testing.T) {
	tests := []struct {
		name       string
		err        error
		wantStatus int
		wantBody   string
	}{
		{
			name:       "message of client error is passed through",
			err:        status.Error(codes.InvalidArgument, "transaction amount must be positive"),
			wantStatus: http.StatusBadRequest,
			wantBody:   `{"error":{"code":"validation_error","message":"transaction amount must be positive"}}`,
		},
		{
			name:       "budget exceeded",
			err:        status.Error(codes.FailedPrecondition, "budget exceeded"),
			wantStatus: http.StatusConflict,
			wantBody:   `{"error":{"code":"conflict","message":"budget exceeded"}}`,
		},
		{
			name:       "unavailable details are hidden",
			err:        status.Error(codes.Unavailable, "connection refused to ledger:9090"),
			wantStatus: http.StatusServiceUnavailable,
			wantBody:   `{"error":{"code":"unavailable","message":"service is temporarily unavailable"}}`,
		},
		{
			name:       "timeout",
			err:        status.Error(codes.DeadlineExceeded, "context deadline exceeded"),
			wantStatus: http.StatusGatewayTimeout,
			wantBody:   `{"error":{"code":"timeout","message":"service did not respond in time"}}`,
		},
		{
			name:       "internal message is hidden",
			err:        status.Error(codes.Internal, "pq: relation \"expenses\" does not exist"),
			wantStatus: http.StatusInternalServerError,
			wantBody:   `{"error":{"code":"internal_error","message":"internal server error"}}`,
		},
		{
			name:       "not a grpc error",
			err:        errors.New("something broke"),
			wantStatus: http.StatusInternalServerError,
			wantBody:   `{"error":{"code":"internal_error","message":"internal server error"}}`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			WriteGRPC(w, httptest.NewRequest(http.MethodGet, "/api/budgets", nil), tt.err)

			if w.Code != tt.wantStatus {
				t.Errorf("expected status %d, got %d", tt.wantStatus, w.Code)
			}
			if body := strings.TrimSpace(w.Body.String()); body != tt.wantBody {
				t.Errorf("unexpected body: %s", body)
			}
		})
	}
}
