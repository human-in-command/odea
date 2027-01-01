package domain

import (
	"cmp"
	"fmt"
	"slices"
)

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

// Two messages or two breadcrumbs are never reordered relative to their own primary key, so a limit truncation can never skip a lower ID.
func MergeDeliveryStreams(messages, breadcrumbs []DeliveryItem, limit int) []DeliveryItem {
	items := make([]DeliveryItem, 0, len(messages)+len(breadcrumbs))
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
