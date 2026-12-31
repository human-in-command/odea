package httpapi

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func (rt *Router) registerCommandUsageRoutes() {
	if rt.deps.CommandUsage == nil {
		return
	}
	rt.mux.HandleFunc("POST /api/v3/connector/usage", rt.handlePostCommandUsage)
}

type commandUsagePayload struct {
	SessionID int64  `json:"session_id"`
	Command   string `json:"command"`
	Outcome   string `json:"outcome"`
	Error     string `json:"error"`
	LeMS      int    `json:"le_ms"`
	Uses      int64  `json:"uses"`
}

type commandUsageBody struct {
	Totals []commandUsagePayload `json:"totals"`
}

// handlePostCommandUsage receives a connector's totals of the commands run on
// its machine. The day is the server's: no machine clock is trusted.
func (rt *Router) handlePostCommandUsage(w http.ResponseWriter, r *http.Request) {
	actor, ok := httpx.RequireConnectorMachine(w, r, rt.deps.Logger)
	if !ok {
		return
	}
	var req commandUsageBody
	if err := httpx.DecodeJSON(w, r, &req, 0); err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	totals := make([]domain.CommandUsageTotal, 0, len(req.Totals))
	for _, t := range req.Totals {
		totals = append(totals, domain.CommandUsageTotal(t))
	}
	totals = domain.NormalizeCommandUsage(totals)
	if err := rt.deps.CommandUsage.AddCommandUsage(r.Context(), actor.MachineID, rt.deps.Clock.Now(), totals); err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, apiv3.CommandUsageAcceptedResponse{Accepted: len(totals)})
}

func (rt *Router) queryCommandUsage(ctx context.Context, viewerUserID int64, now time.Time) domain.CommandUsageReport {
	out := domain.CommandUsageReport{
		Window7d:  domain.BuildCommandUsageWindow(7, nil, nil),
		Window30d: domain.BuildCommandUsageWindow(30, nil, nil),
	}
	if rt.deps.CommandUsage == nil {
		return out
	}
	for _, w := range []*domain.CommandUsageWindow{&out.Window7d, &out.Window30d} {
		got, err := rt.deps.CommandUsage.QueryCommandUsage(ctx, w.Days, domain.CommandUsageSince(now, w.Days), viewerUserID)
		if err != nil {
			if rt.deps.Logger != nil {
				rt.deps.Logger.Warn("command usage query failed", slog.Int("days", w.Days), slog.Any("error", err))
			}
			continue
		}
		domain.FilterCommandUsageAgentsForViewer(&got, viewerUserID)
		*w = got
	}
	return out
}
