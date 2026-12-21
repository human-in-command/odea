package httpapi

import (
	"context"
	"time"
)

// forYouPermissions lists the permission cards of the viewer's active sessions:
// the open permission requests, then the blockages not yet seen of sessions
// that have no open request card.
func (rt *Router) forYouPermissions(ctx context.Context, userID int64, now time.Time) []permissionCard {
	out := make([]permissionCard, 0)
	if rt.deps.UI != nil {
		if rows, err := rt.deps.UI.ListForYouOpenPermissions(ctx, userID, now); err == nil {
			for _, r := range rows {
				out = append(out, permissionCard{request: buildUIPermissionCard(uiPermissionRow{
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
				})})
			}
		}
	}
	return rt.appendPermissionWaitCards(ctx, userID, out)
}

// appendPermissionWaitCards adds the permission wait cards not yet seen, for
// sessions that do not already have an open permission request card.
func (rt *Router) appendPermissionWaitCards(ctx context.Context, userID int64, cards []permissionCard) []permissionCard {
	withRequest := make(map[int64]struct{}, len(cards))
	for _, pc := range cards {
		withRequest[pc.SpacedSessionID()] = struct{}{}
	}
	for _, wc := range rt.loadOpenPermissionWaitCards(ctx, userID) {
		if wc.Seen {
			continue
		}
		if _, dup := withRequest[wc.SessionID]; dup {
			continue
		}
		cards = append(cards, permissionCard{wait: buildPermissionWaitCard(wc, "action")})
	}
	return cards
}
