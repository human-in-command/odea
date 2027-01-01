package domain

import "odea/shared/apiv3"

type SeatHoldEnd string

const (
	SeatHoldStopped          SeatHoldEnd = "stopped"
	SeatHoldEndedByItself    SeatHoldEnd = "ended_by_itself"
	SeatHoldExpired          SeatHoldEnd = "expired"
	SeatHoldMachineRevoked   SeatHoldEnd = "machine_revoked"
	SeatHoldFreedByOwner     SeatHoldEnd = "freed_by_owner"
	SeatHoldLaunchFailed     SeatHoldEnd = "launch_failed"
	SeatHoldHandoffAbandoned SeatHoldEnd = "handoff_abandoned"
	SeatHoldMerged           SeatHoldEnd = "merged"
)

func AllSeatHoldEnds() []SeatHoldEnd {
	return []SeatHoldEnd{
		SeatHoldStopped, SeatHoldEndedByItself, SeatHoldExpired, SeatHoldMachineRevoked,
		SeatHoldFreedByOwner, SeatHoldLaunchFailed, SeatHoldHandoffAbandoned, SeatHoldMerged,
	}
}

func (value SeatHoldEnd) Valid() bool { return inList(value, AllSeatHoldEnds()) }

func SeatHoldEndsGivingBack() []SeatHoldEnd {
	return []SeatHoldEnd{
		SeatHoldStopped, SeatHoldEndedByItself, SeatHoldExpired, SeatHoldMachineRevoked, SeatHoldHandoffAbandoned,
	}
}

func SeatHoldEndOfSession(reason SessionEndReason, handoffAbandoned bool) SeatHoldEnd {
	if handoffAbandoned {
		return SeatHoldHandoffAbandoned
	}
	switch reason {
	case apiv3.SessionEndSessionLeft, apiv3.SessionEndDetached:
		return SeatHoldEndedByItself
	case apiv3.SessionEndExpired:
		return SeatHoldExpired
	case apiv3.SessionEndTokenRevoked:
		return SeatHoldMachineRevoked
	default:
		return SeatHoldStopped
	}
}
