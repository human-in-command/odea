package ui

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

func (h *Handler) PublishUIEvent(ctx context.Context, threadID int64, live domain.LiveEvent) {
	if h.deps.EventBus == nil {
		return
	}
	ev, err := ports.NewEvent(live, "", h.deps.Clock.Now().UTC())
	if err != nil {
		return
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
		_ = h.deps.EventBus.Publish(ctx, ch, evCopy)
	}

	publishOnce(fmt.Sprintf("thread_%d", threadID))
	if h.deps.UI == nil {
		return
	}

	// Route UI updates only to the thread's owner, team channel, and participating
	// human users, and wake up participating machine connectors.
	ownerUserID, teamID, err := h.deps.UI.GetThreadEventTargets(ctx, threadID)
	if err != nil && h.deps.Logger != nil {
		h.deps.Logger.WarnContext(ctx, "thread event targets unread", "thread_id", threadID, "error", err)
	}
	if err == nil {
		if ownerUserID != nil && *ownerUserID > 0 {
			publishOnce(httpx.UIUserEventChannel(*ownerUserID))
		}
		if teamID != nil && *teamID > 0 {
			publishOnce(httpx.UITeamEventChannel(*teamID))
		}
	}

	h.publishThreadParticipantChannels(ctx, threadID, publishOnce)
}

// publishThreadParticipantChannels routes UI updates to the machines and human
// users participating in the thread, so their connectors wake up on the event.
func (h *Handler) publishThreadParticipantChannels(ctx context.Context, threadID int64, publishOnce func(string)) {
	if h.deps.UI == nil {
		return
	}
	targets, err := h.deps.UI.ListThreadParticipantEventTargets(ctx, threadID)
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
func (h *Handler) uiEventChannels(ctx context.Context, actor domain.Actor) []string {
	channels := make([]string, 0, 4)
	if actor.UserID <= 0 {
		if actor.MachineID > 0 {
			channels = append(channels, fmt.Sprintf("machine_%d", actor.MachineID))
		}
		return channels
	}
	channels = append(channels, httpx.UIUserEventChannel(actor.UserID))
	if h.deps.UI == nil {
		return channels
	}
	teamIDs, err := h.deps.UI.ListUserTeamIDs(ctx, actor.UserID)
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

func (h *Handler) HandleUIEvents(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.ActorFromContext(r.Context())
	if !actor.IsAuthenticated() {
		httpx.WriteError(w, r, h.deps.Logger, domain.Unauthorized(
			apiv3.CodeMissingToken,
			"Authentication is required for /api/v3/ui/events.",
			"Sign in via POST /api/v3/ui/login.",
		))
		return
	}
	if actor.Kind != domain.ActorOperator {
		httpx.WriteError(w, r, h.deps.Logger, domain.Forbidden(
			apiv3.CodeNotOperator,
			"Human interface authentication is required for /api/v3/ui/events.",
			"Authenticate with an interface session cookie.",
		))
		return
	}
	if h.deps.EventBus == nil {
		httpx.WriteError(w, r, h.deps.Logger, domain.NewRefusal(
			http.StatusServiceUnavailable,
			apiv3.CodeHTTPError,
			"Real-time event bus is not configured on this server.",
			"Fall back to periodic polling or enable the event bus.",
		))
		return
	}

	channels := h.uiEventChannels(r.Context(), actor)
	if len(channels) == 0 {
		httpx.WriteError(w, r, h.deps.Logger, domain.Forbidden(
			apiv3.CodeNotOperator,
			"An authenticated user identity is required for /api/v3/ui/events.",
			"Sign in via POST /api/v3/ui/login and retry.",
		))
		return
	}

	sub, err := h.deps.EventBus.Subscribe(r.Context(), channels...)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, fmt.Errorf("subscribe ui sse channels: %w", err))
		return
	}
	defer func() {
		// Best-effort unsubscribe on stream exit; context is already done or
		// the connection is closing.
		_ = sub.Close()
	}()

	if actor.Kind == domain.ActorOperator && actor.UserID > 0 {
		h.deps.Presence.StreamOpened(actor.UserID, h.deps.Clock.Now().UTC())
		defer func(uid int64) { h.deps.Presence.StreamClosed(uid, h.deps.Clock.Now().UTC()) }(actor.UserID)
	}
	h.deps.Metrics.IncSSEStreams()
	defer h.deps.Metrics.DecSSEStreams()

	// Exempt this long-lived SSE stream from the HTTP server's WriteTimeout.
	_ = httpx.DisableWriteDeadline(w)

	rc := http.NewResponseController(w)
	hdr := w.Header()
	hdr.Set("Content-Type", "text/event-stream")
	hdr.Set("Cache-Control", "no-cache")
	hdr.Set("Connection", "keep-alive")
	hdr.Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)

	connectedPayload, err := json.Marshal(httpx.SseConnectedPayload{
		UserID:     actor.UserID,
		Channels:   channels,
		ServerTime: h.deps.Clock.Now().UTC().Format(time.RFC3339Nano),
	})
	if err != nil {
		return
	}
	if !httpx.WriteSSEFrame(w, rc, "connected", connectedPayload) {
		return
	}

	heartbeatInterval := h.deps.SSEHeartbeatInterval
	if heartbeatInterval <= 0 {
		heartbeatInterval = httpx.DefaultSSEHeartbeatInterval
	}
	var ended func(context.Context) bool
	if h.deps.BrowserSessionEnded != nil {
		cookie := httpx.ReadInterfaceCookie(r)
		ended = func(ctx context.Context) bool { return h.deps.BrowserSessionEnded(ctx, cookie) }
	}
	httpx.RelaySSE(r.Context(), w, rc, sub.Events(), heartbeatInterval, ended)
}
