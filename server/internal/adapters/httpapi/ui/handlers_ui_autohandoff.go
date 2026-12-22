package ui

import (
	"context"
	"net/http"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
	uiports "odea/server/internal/ports/ui"
	"odea/shared/apiv3"
)

// BuildAutoHandoffPayload returns the user's auto-handoff settings response.
func (h *Handler) BuildAutoHandoffPayload(ctx context.Context, userID int64) (*httpx.AutoHandoffSettingsResponse, error) {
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
	var unread []apiv3.UnreadPart

	if h.deps.UI != nil && userID > 0 {
		st, err := h.deps.UI.GetAutoHandoffSettings(ctx, userID)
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
		unread = st.Unread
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
		Unread:                        unread,
	}, nil
}

func (h *Handler) handleUIAutoHandoffSettings(w http.ResponseWriter, r *http.Request) {
	actor, err := h.requireUIOperator(r)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	payload, err := h.BuildAutoHandoffPayload(r.Context(), actor.UserID)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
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

func (h *Handler) handleSetUIAutoHandoffSettings(w http.ResponseWriter, r *http.Request) {
	actor, err := h.requireUIOperator(r)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if !h.EnsureUIService(w, r) {
		return
	}
	var body autoHandoffSettingsRequest
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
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
	if err := h.deps.UI.UpdateAutoHandoffSettings(r.Context(), actor, update, h.deps.Location); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	payload, err := h.BuildAutoHandoffPayload(r.Context(), actor.UserID)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, payload)
}
