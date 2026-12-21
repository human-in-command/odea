package machines

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/ports"
)

func TestEnrollRequestRateLimitedPerIP(t *testing.T) {
	t.Parallel()

	clk := ports.NewFakeClock(time.Date(2026, 12, 8, 9, 0, 0, 0, time.UTC))
	logger := slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil))
	mux := http.NewServeMux()
	Register(mux, Deps{
		Clock:       clk,
		Logger:      logger,
		RateLimiter: httpx.NewIPRateLimiter(nil, clk),
	})

	do := func(path, body string) int {
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		return rec.Code
	}

	if code := do("/api/v3/enroll", "{not json"); code != http.StatusUnprocessableEntity {
		t.Fatalf("first enroll request status = %d, want 422", code)
	}
	for i := 1; i < EnrollRequestIPRateLimit; i++ {
		if code := do("/api/v3/enroll", "{not json"); code != http.StatusUnprocessableEntity {
			t.Fatalf("enroll request %d status = %d, want 422", i+1, code)
		}
	}

	if code := do("/api/v3/enroll", `{"machine":"laptop","account":"someone","kind":"machine"}`); code != http.StatusTooManyRequests {
		t.Fatalf("enroll request beyond budget status = %d, want 429", code)
	}

	if code := do("/api/v3/enroll/token", "{not json"); code == http.StatusTooManyRequests {
		t.Fatal("token exchange refused as rate-limited, want its own budget")
	}
}
