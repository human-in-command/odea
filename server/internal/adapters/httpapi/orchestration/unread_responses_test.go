package orchestration

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	orchestrationapp "odea/server/internal/app/orchestration"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	orchestrationports "odea/server/internal/ports/orchestration"
	"odea/shared/apiv3"
)

// panelRepo answers the reads of the levels panel with empty lists.
type panelRepo struct {
	orchestrationports.ToolAccountRepository
	orchestrationports.QuotaArbitrationRepository
	orchestrationports.LevelOverrideRepository
	orchestrationports.OrchestrationLevelRepository
	orchestrationports.LevelsPanelRepository
}

func (r *panelRepo) ListToolAccountsByOwner(context.Context, int64) ([]domain.ToolAccount, error) {
	return nil, nil
}
func (r *panelRepo) ListProviderLastLaunches(context.Context, int64) ([]domain.ProviderLastLaunch, error) {
	return nil, nil
}
func (r *panelRepo) ListQuotasByOwner(context.Context, int64) ([]domain.QuotaWindow, error) {
	return nil, nil
}
func (r *panelRepo) ListUserLevelOverrides(context.Context, int64) ([]domain.UserLevelOverride, error) {
	return nil, nil
}
func (r *panelRepo) ListUserLevelModelChoices(context.Context, int64) ([]domain.LevelModelChoice, error) {
	return nil, nil
}
func (r *panelRepo) ListQuotaHistorySince(context.Context, int64, time.Time) ([]domain.QuotaWindow, error) {
	return nil, nil
}
func (r *panelRepo) ListRecentLaunches(context.Context, int64, int) ([]domain.LevelsPanelLaunch, error) {
	return nil, nil
}
func (r *panelRepo) ListRecentHandoffs(context.Context, int64, int) ([]domain.LevelsPanelHandoff, error) {
	return nil, nil
}
func (r *panelRepo) ListOpenSessionModels(context.Context, int64) ([]domain.LevelsPanelSession, error) {
	return nil, nil
}
func (r *panelRepo) ListHiddenNewerModels(context.Context, int64) ([]domain.HiddenNewerModel, error) {
	return nil, nil
}

// The levels panel names the failed read of the session spaces in the JSON it renders.
func TestLevelsPanelNamesAnUnreadProjectIndex(t *testing.T) {
	clk := ports.NewFakeClock(time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC))
	repo := &panelRepo{}
	svc := orchestrationapp.NewService(nil, orchestrationapp.Stores{
		ToolAccounts:   repo,
		Quotas:         repo,
		LevelOverrides: repo,
		Levels:         repo,
		LevelsPanel:    repo,
	}, nil, nil, nil, nil, clk)
	h := &Handler{deps: Deps{
		Logger:        nil,
		Reads:         &httpx.ReadModel{Clock: clk},
		Clock:         clk,
		Orchestration: svc,
		LoadSessionSpaces: func(context.Context, int64, []int64) (map[int64]domain.SpaceSet, []apiv3.UnreadPart) {
			return map[int64]domain.SpaceSet{}, []apiv3.UnreadPart{apiv3.UnreadPartProjectIndex}
		},
	}}
	req := httptest.NewRequest(http.MethodGet, "/api/v3/ui/model-selection/panel?context=work", nil)
	req = req.WithContext(context.WithValue(req.Context(), httpx.ActorContextKey{}, domain.Actor{Kind: domain.ActorOperator, UserID: 7}))
	rec := httptest.NewRecorder()
	h.handleGetUILevelsPanel(rec, req)
	var payload struct {
		Unread []apiv3.UnreadPart `json:"unread"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode %s: %v", rec.Body.String(), err)
	}
	if len(payload.Unread) != 1 || payload.Unread[0] != apiv3.UnreadPartProjectIndex {
		t.Fatalf("unread = %v, want [project_index]", payload.Unread)
	}
}
