package session

import (
	"fmt"
	"net/http"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
	"odea/server/internal/reqcache"
	"odea/shared/apiv3"
)

// handleUIUsageModels serves the comparison of models by launch level (#836).
// It reads the sessions of the usage screen, so both show the same figures.
func (h *Handler) handleUIUsageModels(w http.ResponseWriter, r *http.Request) {
	ctx, timer := httpx.NewStageTimer(reqcache.WithProjectIndexes(httpx.WithPublicNameCache(r.Context())))
	r = r.WithContext(ctx)
	defer func() { timer.LogRouteIfSlow(h.deps.Logger, "GET /api/v3/ui/usage/models", httpx.UiUsageSlowThreshold) }()

	actor, err := h.requireUIOperator(r)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if !h.requireSessionService(w, r) {
		return
	}
	contextMode, err := h.reads().ContextModeParam(r)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	now := h.deps.Clock.Now().UTC()
	win, _, filters, err := h.parseUsageQueryFilters(r, now)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	view := h.computeUsageView(r.Context(), actor, contextMode, win, filters, now, usageViewOptions{}, timer)
	if view.loadErr != nil {
		httpx.WriteError(w, r, h.deps.Logger, view.loadErr)
		return
	}
	in := usageModelsInput(view, filters.Since)
	ids := make([]int64, 0, len(in.Items))
	for _, it := range in.Items {
		ids = append(ids, it.ID)
	}
	chains, err := h.deps.Sessions.GetUsageLaunchChains(r.Context(), actor.UserID, ids)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, fmt.Errorf("usage models: %w", err))
		return
	}
	timer.Mark("chains")
	in.Chain, in.Edges = chains.Sessions, chains.Edges

	out := domain.BuildUsageModels(in)
	out.Since = filters.Since.Format(time.RFC3339Nano)
	out.Until = filters.Until.Format(time.RFC3339Nano)
	httpx.WriteJSON(w, http.StatusOK, out)
}

// usageModelsInput takes from the usage view what the comparison needs: the
// rows of the sessions list, the sessions Odea started and each paid plan's window.
func usageModelsInput(view usageComputedView, since time.Time) domain.UsageModelsInput {
	in := domain.UsageModelsInput{
		Since:    since,
		Items:    make([]apiv3.UsageSessionItem, 0, len(view.screen.Sessions)),
		Launched: make(map[int64]bool, len(view.snap.Launches)),
		Plans:    make(map[int64]domain.UsagePlanWindow, len(view.quotaEstimates)),
	}
	for _, s := range view.screen.Sessions {
		in.Items = append(in.Items, s.Item)
	}
	for id := range view.snap.Launches {
		in.Launched[id] = true
	}
	for _, e := range view.quotaEstimates {
		in.Plans[e.ToolAccountID] = domain.UsagePlanWindow{Window: e.Window, Scope: e.Scope, MeasureCount: e.MeasureCount}
	}
	return in
}
