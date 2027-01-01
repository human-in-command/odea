package domain

import "slices"

type GestureSurroundings struct {
	Asked   []GestureActor
	Present []GestureActor
	Opener  GestureActor
}

func (around GestureSurroundings) CrewsTouchedBy(asked AskedGesture) []int64 {
	var touched []int64
	for _, actor := range asked.Actors() {
		touched = append(touched, around.find(actor).Hold.CrewID)
	}
	if !asked.concernsOnlyItsActors() {
		touched = append(touched, around.Opener.Hold.CrewID)
		for _, present := range around.Present {
			touched = append(touched, present.Hold.CrewID)
		}
	}
	slices.Sort(touched)
	return slices.DeleteFunc(slices.Compact(touched), func(crewID int64) bool { return crewID == 0 })
}

func (around GestureSurroundings) find(asked RecordedActor) GestureActor {
	index := slices.IndexFunc(around.Asked, func(actor GestureActor) bool { return actor.Asked == asked })
	if index < 0 {
		return GestureActor{}
	}
	found := around.Asked[index]
	if found.Session != 0 || found.IsPerson || found.IsGuest {
		return found
	}
	var colleagues []GestureActor
	for _, present := range around.Present {
		if present.Asked.Agent == asked.Agent && present.Session != 0 {
			colleagues = append(colleagues, present)
		}
	}
	if len(colleagues) == 1 {
		return colleagues[0]
	}
	return found
}

func (around GestureSurroundings) threadSeenBy(crewID, threadID int64) CrewThread {
	if threadID == 0 {
		return CrewThread{}
	}
	thread := CrewThread{ID: threadID, OpenedBy: around.Opener.seatIn(crewID), End: PlanThreadEnd{Kind: PlanThreadEndsFreely}}
	for _, present := range around.Present {
		thread.Present = append(thread.Present, present.memberOf(crewID))
	}
	return thread
}
