package domain

import "time"

const ReinforcementStopReason = "reinforcement idle after response delay"

type ReinforcementIdleCandidate struct {
	HoldID           int64
	ActionID         int64
	CrewID           int64
	OwnerUserID      int64
	Seat             SeatKey
	SessionID        int64
	LineageID        int64
	IdleSince        *time.Time
	HasOpenRequest   bool
	HasActiveThread  bool
	HasActiveHandoff bool
	LastSpokeAt      *time.Time
}

func (candidate ReinforcementIdleCandidate) IdleStep(seat Seat, now time.Time) (ReinforcementIdleStep, time.Time) {
	if candidate.HasOpenRequest || candidate.HasActiveThread || candidate.HasActiveHandoff {
		if candidate.IdleSince != nil {
			return ReinforcementIdleClear, time.Time{}
		}
		return ReinforcementIdleNothing, time.Time{}
	}
	if candidate.IdleSince == nil {
		return ReinforcementIdleMark, now
	}
	since := *candidate.IdleSince
	advanced := false
	if candidate.LastSpokeAt != nil && candidate.LastSpokeAt.After(since) {
		since = *candidate.LastSpokeAt
		advanced = true
	}
	if !now.Before(since.Add(seat.answerDelay())) {
		return ReinforcementIdleStop, since
	}
	if advanced {
		return ReinforcementIdleMark, since
	}
	return ReinforcementIdleNothing, since
}
