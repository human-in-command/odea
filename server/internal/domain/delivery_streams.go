package domain

import (
	"cmp"
	"fmt"
	"slices"
)

// WithAnnouncements adds the announcements to the messages, in message order,
// and keeps at most limit of them.
func WithAnnouncements(messages, announcements []DeliveryItem, limit int) []DeliveryItem {
	if len(announcements) == 0 {
		return messages
	}
	messages = append(messages, announcements...)
	slices.SortStableFunc(messages, func(a, b DeliveryItem) int { return cmp.Compare(a.MessageID, b.MessageID) })
	if len(messages) > limit {
		messages = messages[:limit]
	}
	return messages
}

// MergeDeliveryStreams merges the two ID-ordered streams by timestamp without
// ever reordering two messages or two breadcrumbs relative to their own primary
// key, so a limit truncation can never skip a lower ID.
func MergeDeliveryStreams(messages, breadcrumbs []DeliveryItem, limit int) []DeliveryItem {
	items := make([]DeliveryItem, 0, min(limit, len(messages)+len(breadcrumbs)))
	mi, bi := 0, 0
	for len(items) < limit && (mi < len(messages) || bi < len(breadcrumbs)) {
		if mi < len(messages) && (bi >= len(breadcrumbs) || !breadcrumbs[bi].CreatedAt.Before(messages[mi].CreatedAt)) {
			items = append(items, messages[mi])
			mi++
		} else {
			items = append(items, breadcrumbs[bi])
			bi++
		}
	}
	return items
}

// StampDeliveryCursors gives each item the cursor that acknowledges it and all
// those before it.
func StampDeliveryCursors(items []DeliveryItem, afterMsgID, afterBCID int64) {
	curMsg, curBC := afterMsgID, afterBCID
	for i := range items {
		if items[i].Kind == "message" && items[i].MessageID > curMsg {
			curMsg = items[i].MessageID
		}
		if items[i].Kind == "breadcrumb" && items[i].BreadcrumbID > curBC {
			curBC = items[i].BreadcrumbID
		}
		items[i].Cursor = fmt.Sprintf("%d.%d", curMsg, curBC)
	}
}

// ForeignDeliveryAuthors lists the agent authors that do not belong to the
// recipient's account; with an unknown recipient owner, every agent author.
// An agent listed twice wrote twice.
func ForeignDeliveryAuthors(items []DeliveryItem, recipientOwnerID int64) []int64 {
	var ids []int64
	for _, it := range items {
		if it.AuthorAgentID <= 0 || IsHumanAgentType(it.AuthorType) || IsGuestAgentType(it.AuthorType) {
			continue
		}
		if recipientOwnerID == 0 || (it.AuthorOwnerUserID > 0 && it.AuthorOwnerUserID != recipientOwnerID) {
			ids = append(ids, it.AuthorAgentID)
		}
	}
	return ids
}
