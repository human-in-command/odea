package messaging

import "odea/server/internal/domain"

type WakeupPauseContext struct {
	OwnerUserID        int64
	ThreadCrewID       int64
	ThreadHasCrew      bool
	Plan               domain.StructurePlan
	Caller             domain.StructureCaller
	TargetSeats        []domain.SeatKey
	WakeupPaused       bool
	WakeupPausedBySeat domain.SeatKey
}
