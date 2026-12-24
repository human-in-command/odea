package httpx

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// A URL parameter holding a NUL character (here `%00`) gets the clear refusal
// without echoing the received parameter name (GH #2197); a clean address
// passes through.
func TestNULURLMiddlewareRefusesPercent00(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("ok"))
	})
	h := NULURLMiddleware(logger, next)

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/api/v3/search?q=pl%00an", nil))
	if rec.Code != 422 {
		t.Fatalf("status = %d, want 422", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "A text of the request body holds a NUL character") {
		t.Fatalf("refusal names the received parameter: %s", body)
	}
	if strings.Contains(body, "`q`") {
		t.Fatalf("refusal echoes the received parameter name: %s", body)
	}

	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/api/v3/search?q=plan", nil))
	if rec.Code != 200 || rec.Body.String() != "ok" {
		t.Fatalf("clean address refused: %d %s", rec.Code, rec.Body.String())
	}
}
