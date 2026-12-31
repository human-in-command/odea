package messaging

import "odea/server/internal/domain"

// boxDelivery is one session's delivery facts for a thread: its inbox cursor,
// the reads_from floor of the thread, whether occupied, and whether deliverable.
type boxDelivery struct {
	sessionID   int64
	boxUpto     int64
	readsFrom   int64
	busy        bool
	deliverable bool
}

// Each session's level comes from domain.MessageDeliveryLevel, the rule the not-received
// detector also applies.
func messageDeliveryFlags(mid int64, isRead bool, boxes []boxDelivery) (delivered, busy bool) {
	delivered = isRead
	if isRead {
		return delivered, false
	}
	for _, br := range boxes {
		level := domain.MessageDeliveryLevel(domain.MessageDeliveryInput{
			MessageID:      mid,
			ReadsFrom:      br.readsFrom,
			InboxMsgCursor: br.boxUpto,
			Busy:           br.busy,
			Deliverable:    br.deliverable,
		})
		if level == domain.DeliveryLevelDelivered || level == domain.DeliveryLevelBusy {
			delivered = true
		}
		if level == domain.DeliveryLevelBusy {
			busy = true
		}
	}
	return delivered, busy
}
