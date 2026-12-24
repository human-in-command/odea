package session

import (
	"slices"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

// usageUnreadFor drops the parts the caller never gets: an agent session is not
// served the handoffs, so it is not told they could not be read.
func usageUnreadFor(actor domain.Actor, parts []apiv3.UnreadPart) []apiv3.UnreadPart {
	if actor.Kind != domain.ActorSession {
		return parts
	}
	return slices.DeleteFunc(slices.Clone(parts), func(p apiv3.UnreadPart) bool { return p == apiv3.UnreadPartHandoffs })
}

// sessionIDsOf lists the session ids of rows, in order.
func sessionIDsOf(rows []httpx.SessionProjectRow) []int64 {
	ids := make([]int64, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, row.SessionID)
	}
	return ids
}
