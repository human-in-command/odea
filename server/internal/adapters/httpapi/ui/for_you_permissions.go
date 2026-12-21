package ui

import (
	"context"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
)

// forYouPermissions lists the permission cards of the viewer's active sessions:
// the open permission requests, then the blockages not yet seen of sessions
// that have no open request card.
func (h *Handler) forYouPermissions(ctx context.Context, userID int64, now time.Time) []httpx.PermissionCard {
	out := make([]httpx.PermissionCard, 0)
	if h.deps.UI != nil {
		if rows, err := h.deps.UI.ListForYouOpenPermissions(ctx, userID, now); err == nil {
			for _, r := range rows {
				out = append(out, httpx.NewPermissionRequestCard(BuildUIPermissionCard(PermissionRow{
					ID:             r.ID,
					RequestID:      r.RequestID,
					SessionID:      r.SessionID,
					Kind:           r.Kind,
					Tool:           r.Tool,
					InputRaw:       r.InputRaw,
					InputTruncated: r.InputTruncated,
					InputSHA256:    r.InputSHA256,
					OptionsRaw:     r.OptionsRaw,
					State:          r.State,
					Since:          r.Since,
					ExpiresOn:      r.ExpiresOn,
					CreatedAt:      r.CreatedAt,
					SessionCode:    r.SessionCode,
					SessionRole:    r.SessionRole,
					Handle:         r.Handle,
					AgentType:      r.AgentType,
					Repo:           r.Repo,
					Machine:        r.Machine,
				})))
			}
		}
	}
	return h.appendPermissionWaitCards(ctx, userID, out)
}

// appendPermissionWaitCards adds the permission wait cards not yet seen, for
// sessions that do not already have an open permission request card.
func (h *Handler) appendPermissionWaitCards(ctx context.Context, userID int64, cards []httpx.PermissionCard) []httpx.PermissionCard {
	withRequest := make(map[int64]struct{}, len(cards))
	for _, pc := range cards {
		withRequest[pc.SpacedSessionID()] = struct{}{}
	}
	for _, wc := range h.LoadOpenPermissionWaitCards(ctx, userID) {
		if wc.Seen {
			continue
		}
		if _, dup := withRequest[wc.SessionID]; dup {
			continue
		}
		cards = append(cards, httpx.NewPermissionWaitCard(BuildPermissionWaitCard(wc, "action")))
	}
	return cards
}
