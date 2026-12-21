package httpapi

import (
	"context"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
)

// loadDetailHuman loads the name and the human agent of the viewer.
func (rt *Router) loadDetailHuman(ctx context.Context, userID int64) (humanAgentID int64, humanName string) {
	if rt.deps.Messaging == nil || userID <= 0 {
		return 0, ""
	}
	humanName, _ = rt.deps.Messaging.GetUserDisplayNameOrLogin(ctx, userID)
	humanAgentID, _ = rt.deps.Messaging.GetDetailHumanAgentID(ctx, userID)
	return humanAgentID, humanName
}

// loadRepoTints loads the repo colour slots and custom hex colours of a user.
func (rt *Router) loadRepoTints(ctx context.Context, userID int64) (slots map[string]int, colors map[string]string) {
	slots = make(map[string]int)
	colors = make(map[string]string)
	if rt.deps.Messaging == nil || userID <= 0 {
		return slots, colors
	}
	rows, err := rt.deps.Messaging.ListRepoColors(ctx, userID)
	if err != nil {
		return slots, colors
	}
	for _, r := range rows {
		slots[r.Repo] = r.Slot
		if r.Color != nil && *r.Color != "" {
			colors[r.Repo] = *r.Color
		}
	}
	return slots, colors
}

// loadThreadGuests loads the guests (gateways) of a thread.
func (rt *Router) loadThreadGuests(ctx context.Context, threadID int64, now time.Time) []threadGuestResponse {
	guests := make([]threadGuestResponse, 0)
	if rt.deps.Messaging == nil {
		return guests
	}
	rows, err := rt.deps.Messaging.ListThreadGuestsRaw(ctx, threadID)
	if err != nil {
		return guests
	}
	for _, r := range rows {
		g := threadGuestResponse{
			ActivatedAt: httpx.NullableTimeStr(r.ActivatedAt),
			ExpiresOn:   r.ExpiresAt.UTC().Format(time.RFC3339Nano),
			History:     r.Hist,
			Name:        r.Name,
			Permissions: r.Perms,
			SeenAt:      httpx.NullableTimeStr(r.SeenAt),
			State:       domain.GatewayState(r.State),
		}
		if r.ActivatedAt != nil {
			g.Presence = buildGatewayPresence(r.SeenAt, r.PrevCallAt, r.ReadUpto, now)
		}
		guests = append(guests, g)
	}
	return guests
}

// loadHibernatedHandoffs loads, per session, its latest hibernation handoff.
func (rt *Router) loadHibernatedHandoffs(ctx context.Context, sessionIDs []int64) map[int64]threadHandoffResponse {
	out := make(map[int64]threadHandoffResponse)
	if rt.deps.Messaging == nil || len(sessionIDs) == 0 {
		return out
	}
	rows, err := rt.deps.Messaging.ListHibernatedHandoffs(ctx, sessionIDs)
	if err != nil {
		return out
	}
	for _, r := range rows {
		hid := r.ID
		hasNote := r.HasNote
		trig := r.Trigger
		out[r.SessionID] = threadHandoffResponse{HasNote: &hasNote, ID: &hid, State: domain.HandoffState(r.State), Trigger: &trig}
	}
	return out
}

// loadThreadVisibleTo lists who can see a team thread restricted to its
// participants: the humans in it and the owners of the sessions that stand in
// for their team. Nil when it is not restricted or the read fails.
func (rt *Router) loadThreadVisibleTo(ctx context.Context, th domain.ThreadDetail) []string {
	if th.Scope != "team" || th.TeamVisibility != "participants" || rt.deps.Messaging == nil {
		return nil
	}
	names, err := rt.deps.Messaging.ListThreadVisibleToNames(ctx, th.ID)
	if err != nil {
		return nil
	}
	return names
}
