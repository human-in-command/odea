package ui

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	uiapp "odea/server/internal/app/ui"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	uiports "odea/server/internal/ports/ui"
)

type stubUIRepo struct {
	uiports.ViewsRepository
	forYou uiports.UIForYouData
}

func (s *stubUIRepo) GetForYou(context.Context, int64, bool, time.Time) (uiports.UIForYouData, error) {
	return s.forYou, nil
}
func (s *stubUIRepo) GetForYouWithoutAlerts(context.Context, int64, bool, time.Time) (uiports.UIForYouData, error) {
	return s.forYou, nil
}

func TestAdminListEnrollmentsHidesExpired(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 8, 9, 0, 0, 0, time.UTC)
	clk := ports.NewFakeClock(now)
	logger := slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil))
	repo := &stubUIRepo{forYou: uiports.UIForYouData{
		PendingEnrollments: []domain.Enrollment{
			{UserCode: "a1b2c3", MachineName: "laptop", State: "pending", RequestedAt: now.Add(-time.Minute), ExpiresAt: now.Add(9 * time.Minute)},
			{UserCode: "d4e5f6", MachineName: "desk", State: "pending", RequestedAt: now.Add(-20 * time.Minute), ExpiresAt: now.Add(-time.Minute)},
			{UserCode: "g7h8i9", MachineName: "box", State: "approved", RequestedAt: now.Add(-30 * time.Minute), ExpiresAt: now.Add(-10 * time.Minute)},
		},
	}}
	mux := http.NewServeMux()
	Register(mux, Deps{
		Clock:   clk,
		Logger:  logger,
		Metrics: httpx.NewMetrics(nil),
		UI:      uiapp.NewService(uiapp.Stores{Views: repo}, clk, "test"),
	})

	admin := domain.Actor{Kind: domain.ActorOperator, UserID: 1, PlatformAdmin: true}
	listCodes := func(query string) []string {
		req := withActor(httptest.NewRequest(http.MethodGet, "/api/v3/admin/enrollments"+query, nil), admin)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET /api/v3/admin/enrollments%s status = %d: %s", query, rec.Code, rec.Body.String())
		}
		var resp struct {
			Items []map[string]any `json:"items"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatalf("decode response: %v", err)
		}
		codes := make([]string, 0, len(resp.Items))
		for _, item := range resp.Items {
			codes = append(codes, item["user_code"].(string))
		}
		return codes
	}

	if got := listCodes(""); len(got) != 1 || got[0] != "a1b2c3" {
		t.Errorf("default desk view lists %v, want [a1b2c3]", got)
	}
	if got := listCodes("?state=all"); len(got) != 1 || got[0] != "a1b2c3" {
		t.Errorf("state=all lists %v, want [a1b2c3]", got)
	}
	if got := listCodes("?state=approved"); len(got) != 0 {
		t.Errorf("state=approved lists %v, want none (the only approved enrollment has expired)", got)
	}
}
