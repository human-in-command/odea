package domain

type SeatHoldEnd string

const (
	SeatHoldStopped          SeatHoldEnd = "stopped"
	SeatHoldEndedByItself    SeatHoldEnd = "ended_by_itself"
	SeatHoldExpired          SeatHoldEnd = "expired"
	SeatHoldMachineRevoked   SeatHoldEnd = "machine_revoked"
	SeatHoldFreedByOwner     SeatHoldEnd = "freed_by_owner"
	SeatHoldLaunchFailed     SeatHoldEnd = "launch_failed"
	SeatHoldHandoffAbandoned SeatHoldEnd = "handoff_abandoned"
	SeatHoldHandoffMerged    SeatHoldEnd = "handoff_merged"
)

func AllSeatHoldEnds() []SeatHoldEnd {
	return []SeatHoldEnd{
		SeatHoldStopped, SeatHoldEndedByItself, SeatHoldExpired, SeatHoldMachineRevoked,
		SeatHoldFreedByOwner, SeatHoldLaunchFailed, SeatHoldHandoffAbandoned, SeatHoldHandoffMerged,
	}
}

func (value SeatHoldEnd) Valid() bool { return inList(value, AllSeatHoldEnds()) }
