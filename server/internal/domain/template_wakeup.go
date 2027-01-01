package domain

import (
	"slices"
	"time"
)

func (wakeup PlanWakeup) countedFrom(crewID int64, opening time.Time, crew string) Wakeup {
	first := opening.Add(time.Duration(wakeup.After))
	posted := Wakeup{
		Body:         FillCrewName(wakeup.Text, crew),
		SetAt:        opening,
		State:        string(WakeupStateActive),
		TargetCrewID: &crewID,
		TargetSeats:  slices.Clone(wakeup.Seats),
	}
	if wakeup.Every != 0 {
		first = opening.Add(time.Duration(wakeup.Every))
		seconds := int(time.Duration(wakeup.Every).Seconds())
		posted.IntervalSeconds = &seconds
	} else {
		posted.EndsAt = &first
	}
	posted.FirstFireAt, posted.NextFireAt = first, &first
	return posted
}
