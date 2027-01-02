package worker

import "odea/server/internal/domain"

type WakeupRecipients struct {
	Targets    []WakeupRecipientTarget
	EmptySeats []domain.SeatKey
	Targeted   bool
}
