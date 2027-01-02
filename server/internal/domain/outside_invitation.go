package domain

import (
	"time"

	"odea/shared/apiv3"
)

func (thread ThreadSummary) CheckOutsideInvitedAt(invitedAt time.Time) *Refusal {
	if thread.OutsideStoppedAt == nil || !invitedAt.Before(*thread.OutsideStoppedAt) {
		return nil
	}
	return Forbidden(apiv3.CodeOutOfScope,
		"This guest was invited, and never came in, before the thread was linked to a crew, and the owner did not let people from outside read its past.",
		"Create a new invitation for this guest.")
}

func (thread ThreadSummary) CheckGuestCode(guest GatewayRecord) *Refusal {
	if guest.LastSeenAt != nil {
		return nil
	}
	return thread.CheckOutsideInvitedAt(guest.CreatedAt)
}
