package ui

import (
	"context"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	uiapp "odea/server/internal/app/ui"
	"odea/server/internal/domain"
	uiports "odea/server/internal/ports/ui"
)

// forYouHandoffJSON is a session change that ended without a successor, or a
// silent one, shown in For You. Fields follow the sorted JSON names, the order
// the former map encoder used.
type forYouHandoffJSON struct {
	httpx.ForYouSpaces
	httpx.ForYouItemContext
	AbandonCause *domain.HandoffAbandonCause `json:"abandon_cause"`
	AbandonedAt  *string                     `json:"abandoned_at"`
	DoneAt       *string                     `json:"done_at"`
	Feedback     string                      `json:"feedback"`
	ID           int64                       `json:"id"`
	Previous     forYouSessionRef            `json:"previous"`
	Reason       string                      `json:"reason"`
	RequestedAt  string                      `json:"requested_at"`
	Requester    string                      `json:"requester"`
	SessionCode  string                      `json:"session_code"`
	SessionID    int64                       `json:"session_id"`
	State        domain.HandoffState         `json:"state"`
	Successor    *forYouSessionRef           `json:"successor"`
	TriggerKind  domain.HandoffTrigger       `json:"trigger_kind"`

	actionID int64
}

// forYouSessionRef names a session in a handoff card.
type forYouSessionRef struct {
	Code string `json:"code"`
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

func (h *forYouHandoffJSON) SpacedSessionID() int64 { return h.SessionID }

// forYouHandoffs lists the unseen handoffs that deserve a card: the abandoned
// ones and the silent completed ones, decided by the pure domain rule.
func (h *Handler) forYouHandoffs(ctx context.Context, unseen []uiports.UIUnseenHandoff) ([]forYouHandoffJSON, error) {
	now := time.Now().UTC()
	if h.deps.Clock != nil {
		now = h.deps.Clock.Now().UTC()
	}
	filtered, readErr := uiapp.FilterForYouHandoffs(ctx, unseen, h.deps.Ephemeral, now)
	out := make([]forYouHandoffJSON, 0, len(filtered))
	meta := h.loadHandoffMeta(ctx, filtered)
	for _, h := range filtered {
		out = append(out, handoffCardOf(h, meta[h.ID]))
	}
	return out, readErr
}

func handoffCardOf(h uiports.UIUnseenHandoff, hm uiports.UIForYouHandoffMetaRow) forYouHandoffJSON {
	prevName := hm.PrevName
	if prevName == "" {
		prevName = h.SessionCode
	}
	card := forYouHandoffJSON{
		AbandonedAt: httpx.OptionalTimeString(h.AbandonedAt),
		DoneAt:      httpx.OptionalTimeString(hm.DoneAt),
		ID:          h.ID,
		Previous:    forYouSessionRef{Code: h.SessionCode, ID: h.SessionID, Name: prevName},
		Reason:      h.Reason,
		RequestedAt: h.RequestedAt.UTC().Format(time.RFC3339Nano),
		Requester:   hm.Requester,
		SessionCode: h.SessionCode,
		SessionID:   h.SessionID,
		State:       domain.HandoffState(h.State),
		TriggerKind: domain.HandoffTrigger(h.TriggerKind),
	}
	if h.State == "done" {
		card.Feedback = "silent"
	}
	if h.State == domain.HandoffStateAbandoned {
		cause := domain.HandoffAbandonCauseOf(h.AbandonCause)
		card.AbandonCause = &cause
	}
	card.actionID = h.ActionID
	if hm.SuccID != nil {
		card.Successor = &forYouSessionRef{Code: hm.SuccCode, ID: *hm.SuccID, Name: hm.SuccName}
	}
	return card
}

// loadHandoffMeta reads the requester and the sessions around the unseen
// handoffs; without a UI service it reads nothing.
func (h *Handler) loadHandoffMeta(ctx context.Context, unseen []uiports.UIUnseenHandoff) map[int64]uiports.UIForYouHandoffMetaRow {
	meta := make(map[int64]uiports.UIForYouHandoffMetaRow)
	if h.deps.UI == nil || len(unseen) == 0 {
		return meta
	}
	ids := make([]int64, 0, len(unseen))
	for _, h := range unseen {
		ids = append(ids, h.ID)
	}
	loaded, err := h.deps.UI.ListForYouHandoffMeta(ctx, ids)
	if err != nil {
		return meta
	}
	return loaded
}
