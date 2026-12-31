package ui

import (
	"context"
	"time"

	uiapp "odea/server/internal/app/ui"
	"odea/server/internal/domain"
)

type ForYouSessionEndJSON struct {
	ID             int64                      `json:"id"`
	SessionID      int64                      `json:"session_id"`
	SessionCode    string                     `json:"session_code"`
	Role           *string                    `json:"role"`
	Tool           string                     `json:"tool"`
	Machine        string                     `json:"machine"`
	LastActivityAt *time.Time                 `json:"last_activity_at"`
	ThreadID       *int64                     `json:"thread_id"`
	ThreadSubject  string                     `json:"thread_subject"`
	Requester      string                     `json:"requester"`
	Reason         string                     `json:"reason"`
	RequestedAt    time.Time                  `json:"requested_at"`
	State          domain.SessionEndCardState `json:"state"`
	ConnectorStep  domain.SessionEndStep      `json:"connector_step"`
}

func (h *Handler) forYouOwnerCards(ctx context.Context, userID int64) ([]ForYouSessionEndJSON, []ForYouSecretApprovalJSON, []ForYouSubscriptionRequestJSON) {
	if h.deps.UI == nil {
		return forYouSessionEndsJSON(nil), forYouSecretApprovalsJSON(nil), forYouSubscriptionRequestsJSON(nil)
	}
	sessionEnds, approvals, entrustments, err := h.deps.UI.ListForYouOwnerCards(ctx, userID)
	if err != nil && h.deps.Logger != nil {
		h.deps.Logger.WarnContext(ctx, "owner decision cards could not be read", "error", err)
	}
	return forYouSessionEndsJSON(sessionEnds), forYouSecretApprovalsJSON(approvals), forYouSubscriptionRequestsJSON(entrustments)
}

func forYouSessionEndsJSON(cards []uiapp.ForYouSessionEnd) []ForYouSessionEndJSON {
	out := make([]ForYouSessionEndJSON, 0, len(cards))
	for _, card := range cards {
		out = append(out, ForYouSessionEndJSON{
			ID:             card.Row.RequestID,
			SessionID:      card.Row.SessionID,
			SessionCode:    card.Row.SessionCode,
			Role:           card.Row.SessionRole,
			Tool:           card.Tool,
			Machine:        card.Row.Machine,
			LastActivityAt: card.Row.LastSeenAt,
			ThreadID:       card.ThreadID,
			ThreadSubject:  card.ThreadSubject,
			Requester:      card.Row.RequesterHandle,
			Reason:         card.Row.Reason,
			RequestedAt:    card.Row.RequestedAt,
			State:          card.State,
			ConnectorStep:  card.Step,
		})
	}
	return out
}
