package httpapi

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	authapp "odea/server/internal/app/auth"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	authports "odea/server/internal/ports/auth"
)

type activityWiringUISessions struct {
	authports.Sessions
	now time.Time
}

func (s activityWiringUISessions) GetUISessionByTokenHash(context.Context, string) (domain.UISession, domain.User, error) {
	return domain.UISession{ExpiresAt: s.now.Add(time.Hour)}, domain.User{ID: 1, Login: "operator", State: "active"}, nil
}

// The activity route receives its working threads from the messaging handler,
// so the router must build that handler before wiring the callback.
func TestActivityRouteReachesMessagingHandler(t *testing.T) {
	t.Parallel()

	clk := ports.NewFakeClock(time.Date(2026, 12, 1, 15, 0, 0, 0, time.UTC))
	handler := NewRouter(Dependencies{
		Version: "test-v3",
		Clock:   clk,
		Logger:  slog.New(slog.NewJSONHandler(io.Discard, nil)),
		Auth:    authapp.NewService(nil, authapp.Stores{Sessions: activityWiringUISessions{now: clk.Now()}}, clk),
	})

	req := httptest.NewRequest(http.MethodGet, "/api/v3/activity", nil)
	req.AddCookie(&http.Cookie{Name: "__Host-odea_interface", Value: "cookie-value"})
	req.Header.Set("X-Odea-Interface", "1")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/v3/activity: status %d, body %s", rec.Code, rec.Body.String())
	}
	var body struct {
		WorkingThreads map[string]json.RawMessage `json:"working_threads"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode activity: %v", err)
	}
	if body.WorkingThreads == nil {
		t.Fatalf("working_threads missing: %s", rec.Body.String())
	}
}
