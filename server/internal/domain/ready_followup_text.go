package domain

import "fmt"

func (wait CrewWait) LineToFollow(followup ReadyFollowup, hasPastRequests bool) string {
	if followup.IsToItsSeat() {
		return "Odea: this still waits for you. " + wait.LineToAsk(followup.Wait.For, hasPastRequests)
	}
	crew := wait.Move.Crew
	seat, _ := wait.Move.Before.Structure.Plan.seat(followup.Wait.For)
	line := fmt.Sprintf("Odea: a change of your crew %q waits until the seat %q is ready, and ", crew.Name, seat.Name)
	if followup.WasAsked {
		line += "it was reminded and has not answered."
	} else {
		line += "no session of this seat is awake to answer."
	}
	return line + fmt.Sprintf(" You may answer for it: look at what it has in progress, then run: odea crew ready %d --seat %s.", crew.ID, seat.Key)
}
