package ui

import (
	"context"
	"fmt"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
)

func (h *Handler) publishSessionTeamUIEvent(ctx context.Context, sessionIDs []int64, live domain.LiveEvent) {
	if h.deps.EventBus == nil || h.deps.UI == nil || len(sessionIDs) == 0 {
		return
	}
	teams, err := h.deps.UI.ListSessionAncestorTeamIDs(ctx, sessionIDs)
	if err != nil {
		return
	}
	// Callers pass an empty payload: a team channel learns that something moved,
	// not which machine.
	ev, err := ports.NewEvent(live, "", h.deps.Clock.Now().UTC())
	if err != nil {
		return
	}
	for _, teamID := range teams {
		ch := httpx.UITeamEventChannel(teamID)
		ev.Channel = ch
		_ = h.deps.EventBus.Publish(ctx, ch, ev)
	}
}

const (
	teamEventAsyncTimeout = 10 * time.Second
	teamEventAsyncSlots   = 4
)

var teamEventSlots = make(chan struct{}, teamEventAsyncSlots)

// Best effort, off the response path; when every slot is busy it runs inline, so an event is
// delayed, not dropped.
func (h *Handler) PublishSessionTeamUIEventAsync(ctx context.Context, sessionIDs []int64, live domain.LiveEvent) {
	if h.deps.EventBus == nil || h.deps.UI == nil || len(sessionIDs) == 0 {
		return
	}
	ids := append([]int64(nil), sessionIDs...)
	select {
	case teamEventSlots <- struct{}{}:
		bg, cancel := context.WithTimeout(context.WithoutCancel(ctx), teamEventAsyncTimeout)
		go func() {
			defer func() { <-teamEventSlots }()
			defer cancel()
			// The middleware recover does not cover this goroutine: a panic here would end
			// the process, for a best-effort notification.
			defer func() {
				if r := recover(); r != nil && h.deps.Logger != nil {
					h.deps.Logger.Error("panic publishing session team event",
						"event_type", live.LiveEventType(), "sessions", len(ids), "panic", fmt.Sprint(r))
				}
			}()
			h.publishSessionTeamUIEvent(bg, ids, live)
		}()
	default:
		h.publishSessionTeamUIEvent(ctx, ids, live)
	}
}
