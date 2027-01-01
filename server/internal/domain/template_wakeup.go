package domain

import "time"

// A repeated wake-up of a template lasts as long as its thread; the table wants an end.
const templateWakeupHorizon = 10 * 365 * 24 * time.Hour

func (wakeup PlanWakeup) countedFrom(opening time.Time, crew string) Wakeup {
	first := opening.Add(time.Duration(wakeup.After))
	posted := Wakeup{Body: FillCrewName(wakeup.Text, crew), SetAt: opening, State: string(WakeupStateActive)}
	if wakeup.Every != 0 {
		first = opening.Add(time.Duration(wakeup.Every))
		seconds := int(time.Duration(wakeup.Every).Seconds())
		posted.IntervalSeconds = &seconds
	}
	posted.FirstFireAt, posted.NextFireAt, posted.EndsAt = first, &first, first
	if wakeup.Every != 0 {
		posted.EndsAt = opening.Add(templateWakeupHorizon)
	}
	return posted
}
