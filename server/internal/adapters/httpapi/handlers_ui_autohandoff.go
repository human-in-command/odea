package httpapi

import (
	"context"
	"net/http"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
	uiports "odea/server/internal/ports/ui"
)

func (rt *Router) buildAutoHandoffPayload(ctx context.Context, userID int64) (*httpx.AutoHandoffSettingsResponse, error) {
	active := false
	threshold := domain.DefaultAutoSuccessorThreshold
	onUnavailable := false
	wakeupsPaused := domain.DefaultWakeupsPaused
	warmHibernateEnabled := domain.WarmHibernateDefaultEnabled
	warmHibernateIdleMinutes := domain.WarmHibernateDefaultIdleMinutes
	warmHibernateContextMin := domain.WarmHibernateDefaultContextMin
	var warmHibernateFallbackRequests *int
	var warmHibernateFallbackTokens *int64
	var todayCount int64

	if rt.deps.UI != nil && userID > 0 {
		st, err := rt.deps.UI.GetAutoHandoffSettings(ctx, userID)
		if err != nil {
			return nil, err
		}
		active = st.Active
		threshold = st.Threshold
		onUnavailable = st.OnUnavailable
		wakeupsPaused = st.WakeupsPaused
		warmHibernateEnabled = st.WarmHibernateEnabled
		warmHibernateIdleMinutes = st.WarmHibernateIdleMinutes
		warmHibernateContextMin = st.WarmHibernateContextMin
		warmHibernateFallbackRequests = st.WarmHibernateFallbackRequests
		warmHibernateFallbackTokens = st.WarmHibernateFallbackTokens
		todayCount = st.Today
	}

	return &httpx.AutoHandoffSettingsResponse{
		Active:                        active,
		Threshold:                     threshold,
		OnUnavailable:                 onUnavailable,
		WakeupsPaused:                 wakeupsPaused,
		WarmHibernateEnabled:          warmHibernateEnabled,
		WarmHibernateIdleMinutes:      warmHibernateIdleMinutes,
		WarmHibernateContextMin:       warmHibernateContextMin,
		WarmHibernateFallbackRequests: warmHibernateFallbackRequests,
		WarmHibernateFallbackTokens:   warmHibernateFallbackTokens,
		Default:                       domain.DefaultAutoSuccessorThreshold,
		Min:                           domain.MinAutoSuccessorThreshold,
		Max:                           domain.MaxAutoSuccessorThreshold,
		Proposed:                      []int{150000, 200000, 250000, 300000, 400000, 500000, 600000},
		Tools:                         []string{"claude-code", "gemini", "opencode", "pi", "dsh", "vibe", "grok", "zcode"},
		Today:                         todayCount,
	}, nil
}

func (rt *Router) handleUIAutoHandoffSettings(w http.ResponseWriter, r *http.Request) {
	actor, err := rt.requireUIOperator(r)
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	payload, err := rt.buildAutoHandoffPayload(r.Context(), actor.UserID)
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, payload)
}

// autoHandoffSettingsRequest is the decoded body of PUT /api/v3/ui/settings/auto-handoff.
type autoHandoffSettingsRequest struct {
	Active                        *bool  `json:"active"`
	Enabled                       *bool  `json:"enabled"`
	Threshold                     *int   `json:"threshold"`
	OnUnavailable                 *bool  `json:"on_unavailable"`
	WakeupsPaused                 *bool  `json:"wakeups_paused"`
	WarmHibernateEnabled          *bool  `json:"warm_hibernate_enabled"`
	WarmHibernateIdleMinutes      *int   `json:"warm_hibernate_idle_minutes"`
	WarmHibernateContextMin       *int   `json:"warm_hibernate_context_min"`
	WarmHibernateFallbackRequests *int   `json:"warm_hibernate_fallback_requests"`
	WarmHibernateFallbackTokens   *int64 `json:"warm_hibernate_fallback_tokens"`
}

// activeValue resolves the "active" flag, accepting the legacy "enabled" alias.
func (b autoHandoffSettingsRequest) activeValue() *bool {
	if b.Active != nil {
		return b.Active
	}
	return b.Enabled
}

func (rt *Router) handleSetUIAutoHandoffSettings(w http.ResponseWriter, r *http.Request) {
	actor, err := rt.requireUIOperator(r)
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	if !rt.ensureUIService(w, r) {
		return
	}
	var body autoHandoffSettingsRequest
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	update := uiports.UIAutoHandoffSettingsUpdate{
		Active:                        body.activeValue(),
		Threshold:                     body.Threshold,
		OnUnavailable:                 body.OnUnavailable,
		WakeupsPaused:                 body.WakeupsPaused,
		WarmHibernateEnabled:          body.WarmHibernateEnabled,
		WarmHibernateIdleMinutes:      body.WarmHibernateIdleMinutes,
		WarmHibernateContextMin:       body.WarmHibernateContextMin,
		WarmHibernateFallbackRequests: body.WarmHibernateFallbackRequests,
		WarmHibernateFallbackTokens:   body.WarmHibernateFallbackTokens,
	}
	if err := rt.deps.UI.UpdateAutoHandoffSettings(r.Context(), actor, update, rt.deps.Location); err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	payload, err := rt.buildAutoHandoffPayload(r.Context(), actor.UserID)
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, payload)
}
