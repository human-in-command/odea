package httpapi

import (
	"context"
	"sort"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
	uiports "odea/server/internal/ports/ui"
)

// permissionWaitInstruction tells where a blocked session's permission can be
// answered: the card itself never answers the tool.
const permissionWaitInstruction = "Reply in the session's tool."

// buildPermissionWaitCard renders a permission wait card (or a wait read from
// raw activity) for the UI.
func buildPermissionWaitCard(c uiports.PermissionWaitCard, source string) *permissionWaitCard {
	card := &permissionWaitCard{
		AgentType:   httpx.NullableStrPtr(c.AgentType),
		Description: httpx.NullableStrPtr(c.Description),
		Handle:      c.Handle,
		Instruction: permissionWaitInstruction,
		Machine:     c.Machine,
		Repo:        httpx.NullableStrPtr(c.Repo),
		Seen:        c.Seen,
		SessionCode: c.SessionCode,
		SessionID:   c.SessionID,
		SessionRole: httpx.NullableStrPtr(c.SessionRole),
		Since:       c.Key,
		Source:      source,
		Tool:        httpx.NullableStrPtr(c.Tool),
		Type:        domain.ActionTypePermissionWait,
	}
	if source == "action" {
		card.ID = permissionWaitID{action: c.ID}
		card.RequestedOn = c.RequestedAt.UTC().Format(time.RFC3339Nano)
	} else {
		card.ID = permissionWaitID{activitySession: c.SessionID}
	}
	return card
}

// loadOpenPermissionWaitCards returns the open permission wait cards (seen or
// not) of the sessions owned by the user. Ended sessions are skipped.
func (rt *Router) loadOpenPermissionWaitCards(ctx context.Context, ownerUserID int64) []uiports.PermissionWaitCard {
	if rt.deps.UI == nil {
		return nil
	}
	out, err := rt.deps.UI.ListOpenPermissionWaitCards(ctx, ownerUserID)
	if err != nil {
		return nil
	}
	return out
}

// loadThreadActivityPermissionWaits reads, from live activity alone, the
// sessions of the thread owned by the user that are waiting for a permission
// right now. Without a command: it is not known.
func (rt *Router) loadThreadActivityPermissionWaits(ctx context.Context, ownerUserID, threadID int64, now time.Time) []uiports.PermissionWaitCard {
	if rt.deps.Ephemeral == nil || rt.deps.UI == nil {
		return nil
	}
	list, err := rt.deps.UI.ListOwnedThreadOpenSessionsForPermissionWaits(ctx, threadID, ownerUserID)
	if err != nil || len(list) == 0 {
		return nil
	}
	cards := make(map[int64]uiports.PermissionWaitCard, len(list))
	ids := make([]int64, 0, len(list))
	for _, c := range list {
		cards[c.SessionID] = c
		ids = append(ids, c.SessionID)
	}
	pres, err := rt.deps.Ephemeral.GetPresences(ctx, ids)
	if err != nil {
		return nil
	}
	var out []uiports.PermissionWaitCard
	for _, id := range ids {
		p, ok := pres[id]
		if !ok || httpx.IsPresenceActivityStale(now, &p) {
			continue
		}
		if !domain.IsPermissionWaitActivity(domain.NormalizeActivityState(p.ActivityState), p.ActivityDetail) || p.ActivitySince == nil {
			continue
		}
		c := cards[id]
		c.Key = p.ActivitySince.UTC().Format(time.RFC3339Nano)
		out = append(out, c)
	}
	return out
}

// mergeThreadPermissionWaits keeps one entry per session of the thread, most
// precise first: an open permission request, otherwise the wait card (seen or
// not), otherwise the wait read from raw activity. Oldest wait first.
func mergeThreadPermissionWaits(requests, waitCards, activity []permissionCard, inThread map[int64]struct{}) []permissionCard {
	out := make([]permissionCard, 0, len(requests))
	taken := map[int64]struct{}{}
	add := func(list []permissionCard, filter bool) {
		for _, c := range list {
			sid := c.SpacedSessionID()
			if filter {
				if _, ok := inThread[sid]; !ok {
					continue
				}
			}
			if _, dup := taken[sid]; dup {
				continue
			}
			taken[sid] = struct{}{}
			out = append(out, c)
		}
	}
	add(requests, false)
	add(waitCards, true)
	add(activity, false)
	sort.SliceStable(out, func(i, j int) bool {
		return out[i].since() < out[j].since()
	})
	return out
}
