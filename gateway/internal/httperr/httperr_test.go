package httperr

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestWrite(t *testing.T) {
	w := httptest.NewRecorder()
	Write(w, http.StatusBadRequest, CodeValidation, "amount must be positive")

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected status 400, got %d", w.Code)
	}
	if ct := w.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		t.Errorf("expected application/json, got %q", ct)
	}
	want := `{"error":{"code":"validation_error","message":"amount must be positive"}}`
	if body := strings.TrimSpace(w.Body.String()); body != want {
		t.Errorf("unexpected body: %s", body)
	}
}
