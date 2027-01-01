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
		"This guest was invited before the thread was linked to a crew, and the owner did not let people from outside read its past.",
		"Create a new invitation for this guest.")
}
