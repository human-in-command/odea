package ui

import (
	"context"
	"time"

	uiapp "odea/server/internal/app/ui"
)

type ForYouSecretApprovalJSON struct {
	ID                 int64     `json:"id"`
	Label              string    `json:"label"`
	Sender             string    `json:"sender"`
	SenderSessionCode  string    `json:"sender_session_code"`
	SenderRole         *string   `json:"sender_role"`
	Recipient          string    `json:"recipient"`
	RecipientSessionID int64     `json:"recipient_session_id"`
	RecipientTool      string    `json:"recipient_tool"`
	RecipientOwner     string    `json:"recipient_owner"`
	RecipientTeams     []string  `json:"recipient_teams"`
	ThreadID           int64     `json:"thread_id"`
	ThreadSubject      string    `json:"thread_subject"`
	RequestedAt        time.Time `json:"requested_at"`
	ExpiresAt          time.Time `json:"expires_at"`
}

func (h *Handler) forYouSecretApprovals(ctx context.Context, userID int64) []ForYouSecretApprovalJSON {
	if h.deps.UI == nil {
		return make([]ForYouSecretApprovalJSON, 0)
	}
	cards, err := h.deps.UI.ListForYouSecretApprovals(ctx, userID)
	if err != nil {
		if h.deps.Logger != nil {
			h.deps.Logger.WarnContext(ctx, "secret approval cards could not be read", "error", err)
		}
		return make([]ForYouSecretApprovalJSON, 0)
	}
	return forYouSecretApprovalsJSON(cards)
}

func forYouSecretApprovalsJSON(cards []uiapp.ForYouSecretApproval) []ForYouSecretApprovalJSON {
	out := make([]ForYouSecretApprovalJSON, 0, len(cards))
	for _, card := range cards {
		out = append(out, ForYouSecretApprovalJSON{
			ID:                 card.Row.SecretID,
			Label:              card.Row.Label,
			Sender:             card.Row.SenderHandle,
			SenderSessionCode:  card.Row.SenderSessionCode,
			SenderRole:         card.Row.SenderRole,
			Recipient:          card.Row.RecipientHandle,
			RecipientSessionID: card.Row.RecipientSessionID,
			RecipientTool:      card.RecipientTool,
			RecipientOwner:     card.Row.RecipientOwner,
			RecipientTeams:     append([]string{}, card.Row.RecipientTeams...),
			ThreadID:           card.Row.ThreadID,
			ThreadSubject:      card.Row.ThreadSubject,
			RequestedAt:        card.Row.RequestedAt,
			ExpiresAt:          card.Row.ExpiresAt,
		})
	}
	return out
}
