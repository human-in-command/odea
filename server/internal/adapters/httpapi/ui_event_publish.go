package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	"odea/shared/apiv3"
)

func (rt *Router) publishUIEvent(ctx context.Context, eventType string, threadID int64, payload any) {
	if rt.deps.EventBus == nil {
		return
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return
	}
	ev := ports.Event{
		Type:       eventType,
		Payload:    raw,
		OccurredAt: rt.deps.Clock.Now().UTC(),
	}
	if threadID <= 0 {
		return
	}

	seen := make(map[string]struct{}, 8)
	publishOnce := func(ch string) {
		if ch == "" {
			return
		}
		if _, dup := seen[ch]; dup {
			return
		}
		seen[ch] = struct{}{}
		evCopy := ev
		evCopy.Channel = ch
		_ = rt.deps.EventBus.Publish(ctx, ch, evCopy)
	}

	publishOnce(fmt.Sprintf("thread_%d", threadID))
	if rt.deps.UI == nil {
		return
	}

	// Route UI updates only to the thread's owner, team channel, and participating
	// human users, and wake up participating machine connectors.
	if ownerUserID, teamID, err := rt.deps.UI.GetThreadEventTargets(ctx, threadID); err == nil {
		if ownerUserID != nil && *ownerUserID > 0 {
			publishOnce(httpx.UIUserEventChannel(*ownerUserID))
		}
		if teamID != nil && *teamID > 0 {
			publishOnce(httpx.UITeamEventChannel(*teamID))
		}
	}

	rt.publishThreadParticipantChannels(ctx, threadID, publishOnce)
}

// publishThreadParticipantChannels routes UI updates to the machines and human
// users participating in the thread, so their connectors wake up on the event.
func (rt *Router) publishThreadParticipantChannels(ctx context.Context, threadID int64, publishOnce func(string)) {
	if rt.deps.UI == nil {
		return
	}
	targets, err := rt.deps.UI.ListThreadParticipantEventTargets(ctx, threadID)
	if err != nil {
		return
	}
	for _, t := range targets {
		if t.MachineID != nil && *t.MachineID > 0 {
			publishOnce(fmt.Sprintf("machine_%d", *t.MachineID))
		}
		if t.UserID != nil && *t.UserID > 0 {
			publishOnce(httpx.UIUserEventChannel(*t.UserID))
		}
	}
}

// uiEventChannels lists the event channels the actor's stream subscribes to:
// their own and their teams', or their machine's.
func (rt *Router) uiEventChannels(ctx context.Context, actor domain.Actor) []string {
	channels := make([]string, 0, 4)
	if actor.UserID <= 0 {
		if actor.MachineID > 0 {
			channels = append(channels, fmt.Sprintf("machine_%d", actor.MachineID))
		}
		return channels
	}
	channels = append(channels, httpx.UIUserEventChannel(actor.UserID))
	if rt.deps.UI == nil {
		return channels
	}
	teamIDs, err := rt.deps.UI.ListUserTeamIDs(ctx, actor.UserID)
	if err != nil {
		return channels
	}
	for _, tid := range teamIDs {
		if tid > 0 {
			channels = append(channels, httpx.UITeamEventChannel(tid))
		}
	}
	return channels
}

func (rt *Router) handleUIEvents(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.ActorFromContext(r.Context())
	if !actor.IsAuthenticated() {
		httpx.WriteError(w, r, rt.deps.Logger, domain.Unauthorized(
			apiv3.CodeMissingToken,
			"Authentication is required for /api/v3/ui/events.",
			"Sign in via POST /api/v3/ui/login.",
		))
		return
	}
	if actor.Kind != domain.ActorOperator {
		httpx.WriteError(w, r, rt.deps.Logger, domain.Forbidden(
			apiv3.CodeNotOperator,
			"Human interface authentication is required for /api/v3/ui/events.",
			"Authenticate with an interface session cookie.",
		))
		return
	}
	if rt.deps.EventBus == nil {
		httpx.WriteError(w, r, rt.deps.Logger, domain.NewRefusal(
			http.StatusServiceUnavailable,
			apiv3.CodeHTTPError,
			"Real-time event bus is not configured on this server.",
			"Fall back to periodic polling or enable the event bus.",
		))
		return
	}

	channels := rt.uiEventChannels(r.Context(), actor)
	if len(channels) == 0 {
		httpx.WriteError(w, r, rt.deps.Logger, domain.Forbidden(
			apiv3.CodeNotOperator,
			"An authenticated user identity is required for /api/v3/ui/events.",
			"Sign in via POST /api/v3/ui/login and retry.",
		))
		return
	}

	sub, err := rt.deps.EventBus.Subscribe(r.Context(), channels...)
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, fmt.Errorf("subscribe ui sse channels: %w", err))
		return
	}
	defer func() {
		// Best-effort unsubscribe on stream exit; context is already done or
		// the connection is closing.
		_ = sub.Close()
	}()

	if actor.Kind == domain.ActorOperator && actor.UserID > 0 {
		rt.presence.StreamOpened(actor.UserID, rt.deps.Clock.Now().UTC())
		defer func(uid int64) { rt.presence.StreamClosed(uid, rt.deps.Clock.Now().UTC()) }(actor.UserID)
	}
	rt.deps.Metrics.IncSSEStreams()
	defer rt.deps.Metrics.DecSSEStreams()

	// Exempt this long-lived SSE stream from the HTTP server's WriteTimeout.
	_ = httpx.DisableWriteDeadline(w)

	rc := http.NewResponseController(w)
	h := w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-cache")
	h.Set("Connection", "keep-alive")
	h.Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)

	connectedPayload, err := json.Marshal(httpx.SseConnectedPayload{
		UserID:     actor.UserID,
		Channels:   channels,
		ServerTime: rt.deps.Clock.Now().UTC().Format(time.RFC3339Nano),
	})
	if err != nil {
		return
	}
	if !httpx.WriteSSEFrame(w, rc, "connected", connectedPayload) {
		return
	}

	heartbeatInterval := rt.deps.SSEHeartbeatInterval
	if heartbeatInterval <= 0 {
		heartbeatInterval = httpx.DefaultSSEHeartbeatInterval
	}
	httpx.RelaySSE(r.Context(), w, rc, sub.Events(), heartbeatInterval)
}
