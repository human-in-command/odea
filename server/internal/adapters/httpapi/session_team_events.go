package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/ports"
)

// publishSessionTeamUIEvent notifies team channels of any open team threads where the given
// sessions participate so collaborators see live working/presence updates without leaking
// machine internals or private threads.
func (rt *Router) publishSessionTeamUIEvent(ctx context.Context, sessionIDs []int64, eventType string) {
	if rt.deps.EventBus == nil || rt.deps.UI == nil || len(sessionIDs) == 0 {
		return
	}
	teams, err := rt.deps.UI.ListSessionAncestorTeamIDs(ctx, sessionIDs)
	if err != nil {
		return
	}
	payload, _ := json.Marshal(map[string]any{})
	now := rt.deps.Clock.Now().UTC()
	for _, teamID := range teams {
		ch := httpx.UITeamEventChannel(teamID)
		_ = rt.deps.EventBus.Publish(ctx, ch, ports.Event{
			Channel:    ch,
			Type:       eventType,
			Payload:    payload,
			OccurredAt: now,
		})
	}
}

const (
	teamEventAsyncTimeout = 10 * time.Second
	teamEventAsyncSlots   = 4
)

// teamEventSlots bounds the notifications running behind responses.
var teamEventSlots = make(chan struct{}, teamEventAsyncSlots)

// publishSessionTeamUIEventAsync is publishSessionTeamUIEvent off the response path, for
// the connector routes that fire it on every report: the notification is best effort and
// the connector does not wait for it. When every slot is busy it runs inline instead, so an
// event is delayed rather than dropped.
func (rt *Router) publishSessionTeamUIEventAsync(ctx context.Context, sessionIDs []int64, eventType string) {
	if rt.deps.EventBus == nil || rt.deps.UI == nil || len(sessionIDs) == 0 {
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
				if r := recover(); r != nil && rt.deps.Logger != nil {
					rt.deps.Logger.Error("panic publishing session team event",
						"event_type", eventType, "sessions", len(ids), "panic", fmt.Sprint(r))
				}
			}()
			rt.publishSessionTeamUIEvent(bg, ids, eventType)
		}()
	default:
		rt.publishSessionTeamUIEvent(ctx, ids, eventType)
	}
}
