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
	Machine      string                      `json:"machine"`
	MachineID    *int64                      `json:"machine_id"`
	Previous     forYouSessionRef            `json:"previous"`
	Reason       string                      `json:"reason"`
	RequestedAt  string                      `json:"requested_at"`
	Requester    string                      `json:"requester"`
	SessionCode  string                      `json:"session_code"`
	SessionID    int64                       `json:"session_id"`
	State        domain.HandoffState         `json:"state"`
	Successor    *forYouSessionRef           `json:"successor"`
	TriedTools   []string                    `json:"tried_tools,omitempty"`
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

func (h *Handler) forYouHandoffs(ctx context.Context, unseen []uiports.UIUnseenHandoff) ([]forYouHandoffJSON, error) {
	now := time.Now().UTC()
	if h.deps.Clock != nil {
		now = h.deps.Clock.Now().UTC()
	}
	filtered, readErr := uiapp.FilterForYouHandoffs(ctx, unseen, h.deps.Ephemeral, now)
	out := make([]forYouHandoffJSON, 0, len(filtered))
	for _, h := range filtered {
		var meta uiports.UIForYouHandoffMetaRow
		if h.Meta != nil {
			meta = *h.Meta
		}
		out = append(out, handoffCardOf(h, meta))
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
		Machine:     h.Machine,
		MachineID:   h.MachineID,
		Previous:    forYouSessionRef{Code: h.SessionCode, ID: h.SessionID, Name: prevName},
		Reason:      h.Reason,
		RequestedAt: h.RequestedAt.UTC().Format(time.RFC3339Nano),
		Requester:   hm.Requester,
		SessionCode: h.SessionCode,
		SessionID:   h.SessionID,
		State:       domain.HandoffState(h.State),
		TriedTools:  h.TriedTools,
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
