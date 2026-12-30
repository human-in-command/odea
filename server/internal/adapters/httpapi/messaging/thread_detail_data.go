package messaging

import (
	"context"
	"errors"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

// loadDetailHuman loads the name and the human agent of the viewer.
func (h *Handler) loadDetailHuman(ctx context.Context, userID int64) (humanAgentID int64, humanName string, err error) {
	if h.deps.Messaging == nil || userID <= 0 {
		return 0, "", nil
	}
	humanName, err = h.deps.Messaging.GetUserDisplayNameOrLogin(ctx, userID)
	if err != nil && !errors.Is(err, domain.ErrNotFound) {
		return 0, "", err
	}
	humanAgentID, err = h.deps.Messaging.GetDetailHumanAgentID(ctx, userID)
	if err != nil && !errors.Is(err, domain.ErrNotFound) {
		return 0, "", err
	}
	return humanAgentID, humanName, nil
}

// loadRepoTints loads the repo colour slots and custom hex colours of a user.
func (h *Handler) loadRepoTints(ctx context.Context, userID int64) (slots map[string]int, colors map[string]string) {
	slots = make(map[string]int)
	colors = make(map[string]string)
	if h.deps.Messaging == nil || userID <= 0 {
		return slots, colors
	}
	rows, err := h.deps.Messaging.ListRepoColors(ctx, userID)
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

// loadThreadTakeovers loads the handoffs behind a thread's sessions. A failed
// read only costs the shades, so it is logged and the thread is still served.
func (h *Handler) loadThreadTakeovers(ctx context.Context, userID int64, thread domain.ThreadDetail, sessionIDs []int64) map[string]apiv3.SessionTakeover {
	if h.deps.Messaging == nil {
		return httpx.TakeoversByCode(nil)
	}
	list, err := h.deps.Messaging.ListThreadTakeovers(ctx, userID, thread.ID, sessionIDs)
	if err != nil {
		h.deps.Logger.WarnContext(ctx, "thread takeovers unread", "thread_id", thread.ID, "error", err)
	}
	return httpx.TakeoversByCode(list)
}

func (h *Handler) loadThreadTints(ctx context.Context, userID int64, thread domain.ThreadDetail, sessionIDs []int64, repos []string) apiv3.ThreadTints {
	slots, colors := h.loadRepoTints(ctx, userID)
	takeovers := h.loadThreadTakeovers(ctx, userID, thread, sessionIDs)
	for _, t := range takeovers {
		repos = append(repos, t.Repo)
	}
	domain.FillProjectColors(slots, colors, repos...)
	tints := apiv3.ThreadTints{Colors: colors, Slots: slots, Takeovers: takeovers}
	if h.deps.Messaging == nil {
		return tints
	}
	shades, err := h.deps.Messaging.ListThreadShades(ctx, userID, thread.ID, sessionIDs)
	if err != nil {
		h.deps.Logger.WarnContext(ctx, "thread shades unread", "thread_id", thread.ID, "error", err)
	}
	tints.Shades = shades
	return tints
}

// loadThreadGuests loads the guests (gateways) of a thread.
func (h *Handler) loadThreadGuests(ctx context.Context, threadID int64, now time.Time) []threadGuestResponse {
	guests := make([]threadGuestResponse, 0)
	if h.deps.Messaging == nil {
		return guests
	}
	rows, err := h.deps.Messaging.ListThreadGuestsRaw(ctx, threadID)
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
			g.Presence = httpx.BuildGatewayPresence(r.SeenAt, r.PrevCallAt, r.ReadUpto, now)
		}
		guests = append(guests, g)
	}
	return guests
}

// loadHibernatedHandoffs loads, per session, its latest hibernation handoff.
func (h *Handler) loadHibernatedHandoffs(ctx context.Context, sessionIDs []int64) map[int64]threadHandoffResponse {
	out := make(map[int64]threadHandoffResponse)
	if h.deps.Messaging == nil || len(sessionIDs) == 0 {
		return out
	}
	rows, err := h.deps.Messaging.ListHibernatedHandoffs(ctx, sessionIDs)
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
func (h *Handler) loadThreadVisibleTo(ctx context.Context, th domain.ThreadDetail) []string {
	if th.Scope != "team" || th.TeamVisibility != "participants" || h.deps.Messaging == nil {
		return nil
	}
	names, err := h.deps.Messaging.ListThreadVisibleToNames(ctx, th.ID)
	if err != nil {
		return nil
	}
	return names
}

func (h *Handler) loadThreadSteps(ctx context.Context, threadID int64) ([]domain.ThreadStep, error) {
	if h.deps.Messaging == nil {
		return []domain.ThreadStep{}, nil
	}
	return h.deps.Messaging.ListThreadSteps(ctx, threadID)
}
