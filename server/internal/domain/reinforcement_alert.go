package domain

import "time"

type ReinforcementAlert struct {
	CrewID        int64
	Seat          SeatKey
	Reason        ReinforcementReason
	ToldAt        time.Time
	ToldSessionID *int64
}

func (alert ReinforcementAlert) NeedsTell(reason ReinforcementReason, hasAboveHolder bool) bool {
	if alert.Reason != reason {
		return true
	}
	return alert.ToldSessionID == nil && hasAboveHolder
}
