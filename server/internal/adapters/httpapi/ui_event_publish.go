package httpapi

import (
	"context"
	"encoding/json"
	"fmt"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/ports"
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
