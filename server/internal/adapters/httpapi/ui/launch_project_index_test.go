package ui

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	uiapp "odea/server/internal/app/ui"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
)

// The offers say where a session can start: when the project index cannot be read, the
// launch answers unavailable (503) instead of offering nothing as if there were no project.
func TestLaunchOffersUnavailableWhenProjectIndexFails(t *testing.T) {
	clock := ports.NewFakeClock(time.Date(2026, 12, 23, 9, 0, 0, 0, time.UTC))
	h := &Handler{deps: Deps{
		DBReady: true,
		Clock:   clock,
		UI: uiapp.NewService(uiapp.Stores{
			Launch:       goldenLaunchRepo{},
			ProjectIndex: &projectIndexUIRepo{err: errors.New("db unavailable")},
		}, clock, "test"),
	}}
	_, _, _, err := h.queryLaunchOffers(context.Background(), 7)
	if err == nil {
		t.Fatal("queryLaunchOffers returned no error with an unreadable project index")
	}
	var refusal *domain.Refusal
	if !errors.As(err, &refusal) || refusal.Status != http.StatusServiceUnavailable {
		t.Fatalf("queryLaunchOffers error = %v (%T), want a 503 refusal", err, err)
	}
}
