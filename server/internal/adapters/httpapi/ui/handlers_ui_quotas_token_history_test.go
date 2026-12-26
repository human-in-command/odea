package ui

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	uiapp "odea/server/internal/app/ui"
	"odea/server/internal/ports"
)

func TestHandleUIQuotasTokenHistory(t *testing.T) {
	now := time.Date(2026, 12, 21, 10, 30, 45, 0, time.UTC)
	start := now.Add(-7 * 24 * time.Hour).Truncate(time.Minute)
	var gotOwner int64
	var gotNow time.Time
	h := NewHandler(Deps{
		Clock: ports.NewFakeClock(now),
		UI:    uiapp.NewService(uiapp.Stores{}, ports.NewFakeClock(now), "test"),
		GetPlanTokenTotals: func(_ context.Context, ownerUserID int64, at time.Time) ([]httpx.PlanTokenTotal, time.Time, error) {
			gotOwner = ownerUserID
			gotNow = at
			return []httpx.PlanTokenTotal{
				{Tool: "claude-code", Points: []httpx.PlanTokenPoint{{Hour: 0, Tokens: 150}, {Hour: 2, Tokens: 15}}},
				{Tool: "zcode", Points: []httpx.PlanTokenPoint{{Hour: 5, Tokens: 1000}}},
			}, start, nil
		},
	})
	rec := httptest.NewRecorder()
	h.handleUIQuotasTokenHistory(rec, operatorRequest("/api/v3/ui/quotas/token-history"))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	if gotOwner != 7 || !gotNow.Equal(now) {
		t.Fatalf("bridge called with owner=%d now=%v", gotOwner, gotNow)
	}
	var payload struct {
		Start   string `json:"start"`
		StepMin int    `json:"step_min"`
		Tools   []struct {
			Tool   string     `json:"tool"`
			Points [][2]int64 `json:"points"`
		} `json:"tools"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if payload.Start != start.Format(time.RFC3339Nano) || payload.StepMin != 60 {
		t.Fatalf("unexpected header: %+v", payload)
	}
	if len(payload.Tools) != 2 || payload.Tools[0].Tool != "claude-code" || len(payload.Tools[0].Points) != 2 {
		t.Fatalf("unexpected tools: %+v", payload.Tools)
	}
	for _, want := range []string{`"points":[[0,150],[2,15]]`, `"tool":"zcode","points":[[5,1000]]`} {
		if !strings.Contains(rec.Body.String(), want) {
			t.Fatalf("missing %s in %s", want, rec.Body.String())
		}
	}
}

func TestHandleUIQuotasTokenHistoryEmptyIsNeverNull(t *testing.T) {
	now := time.Date(2026, 12, 21, 10, 30, 0, 0, time.UTC)
	h := NewHandler(Deps{
		Clock: ports.NewFakeClock(now),
		UI:    uiapp.NewService(uiapp.Stores{}, ports.NewFakeClock(now), "test"),
		GetPlanTokenTotals: func(context.Context, int64, time.Time) ([]httpx.PlanTokenTotal, time.Time, error) {
			return nil, now.Add(-7 * 24 * time.Hour), nil
		},
	})
	rec := httptest.NewRecorder()
	h.handleUIQuotasTokenHistory(rec, operatorRequest("/api/v3/ui/quotas/token-history"))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"tools":[]`) {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
}

func TestHandleUIQuotasTokenHistoryWithoutBridgeIsUnavailable(t *testing.T) {
	now := time.Date(2026, 12, 21, 10, 30, 0, 0, time.UTC)
	h := NewHandler(Deps{
		Clock: ports.NewFakeClock(now),
		UI:    uiapp.NewService(uiapp.Stores{}, ports.NewFakeClock(now), "test"),
	})
	rec := httptest.NewRecorder()
	h.handleUIQuotasTokenHistory(rec, operatorRequest("/api/v3/ui/quotas/token-history"))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
}

func TestHandleUIQuotasTokenHistoryPropagatesBridgeError(t *testing.T) {
	now := time.Date(2026, 12, 21, 10, 30, 0, 0, time.UTC)
	h := NewHandler(Deps{
		Clock: ports.NewFakeClock(now),
		UI:    uiapp.NewService(uiapp.Stores{}, ports.NewFakeClock(now), "test"),
		GetPlanTokenTotals: func(context.Context, int64, time.Time) ([]httpx.PlanTokenTotal, time.Time, error) {
			return nil, now, errors.New("db down")
		},
	})
	rec := httptest.NewRecorder()
	h.handleUIQuotasTokenHistory(rec, operatorRequest("/api/v3/ui/quotas/token-history"))
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
}
