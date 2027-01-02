package domain

import "time"

type ReinforcementAlert struct {
	CrewID        int64
	Seat          SeatKey
	Reason        ReinforcementReason
	ToldAt        time.Time
	ToldSessionID *int64
	LastRequestID *int64
}

func (alert ReinforcementAlert) NeedsTell(reason ReinforcementReason, hasAboveHolder bool) bool {
	if alert.Reason != reason {
		return true
	}
	return alert.ToldSessionID == nil && hasAboveHolder
}

func (alert ReinforcementAlert) BlocksRetry(peakRequestID int64) bool {
	return alert.Reason == ReinforcementNoAgent && alert.LastRequestID != nil && peakRequestID <= *alert.LastRequestID
}

func (alert ReinforcementAlert) AlreadyObserved(callingRequestID int64) bool {
	return alert.Reason == ReinforcementObserved && alert.LastRequestID != nil && callingRequestID <= *alert.LastRequestID
}
