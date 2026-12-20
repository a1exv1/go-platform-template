package httpapi_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/a1exv1/go-platform-template/tests/service-http/internal/transport/httpapi"
)

func TestPing(t *testing.T) {
	rec := httptest.NewRecorder()
	httpapi.Ping().ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/ping", http.NoBody))
	if rec.Code != http.StatusOK || rec.Body.String() != "pong\n" {
		t.Fatalf("код %d, тело %q", rec.Code, rec.Body.String())
	}
}
