package domain

import (
	"fmt"
	"slices"
	"strings"
)

func (wait CrewWait) hasReceiver(key SeatKey) bool {
	loads := make([]SeatPlaceLoad, 0, len(wait.Places))
	for _, place := range wait.Places {
		loads = append(loads, SeatPlaceLoad{SeatPlace: place})
	}
	return len(wait.Move.ReceiversOf(key, loads)) > 0
}

func (wait CrewWait) whatGoes(key SeatKey, hasPastRequests bool) string {
	before := wait.Move.Before.Structure.Plan
	seat, _ := before.seat(key)
	switch {
	case wait.Move.IsRemoval:
		return "The crew is being dissolved: sessions launched for the crew will be stopped, threads created by it will be closed, and pre-existing sessions and linked threads will be spared."
	case wait.Move.takesSeat(key) && wait.hasReceiver(key):
		line := fmt.Sprintf("Your seat %q is removed: once the change applies, your session is stopped, and your open requests go to a seat above.", seat.Name)
		if hasPastRequests {
			line += " Those from before a thread was linked only go to a seat approved to read that past: answer them first."
		}
		return line
	case wait.Move.takesSeat(key):
		return fmt.Sprintf("Your seat %q is removed: once the change applies, your session is stopped. Nobody holds a seat above yours, so your open requests go to the owner: answer them first.", seat.Name)
	}
	var lost []string
	for _, loss := range wait.Move.lossesOf(key) {
		thread := findPlanThread(before.Threads, loss.Thread)
		name := FillCrewName(thread.Name, wait.Move.Crew.Name)
		switch {
		case loss.Participant.Party == "" && wait.Move.staysOpen(loss.Thread):
			after := " and stays open"
			if slices.Contains(wait.Move.ClosedLinked, loss.Thread) {
				after = ""
			}
			lost = append(lost, fmt.Sprintf("the thread %q leaves the plan%s", name, after))
		case loss.Participant.Party == "":
			lost = append(lost, fmt.Sprintf("the thread %q closes", name))
		case loss.Participant.Party == PlanPartySeat && loss.Participant.Seat == key:
			lost = append(lost, fmt.Sprintf("your seat leaves the thread %q", name))
		case loss.Participant.Party == PlanPartySeat:
			other, _ := before.seat(loss.Participant.Seat)
			lost = append(lost, fmt.Sprintf("the seat %q leaves the thread %q", other.Name, name))
		default:
			lost = append(lost, fmt.Sprintf("%s no longer enters the thread %q", loss.Participant.nameIn("the owner"), name))
		}
	}
	return "What goes: " + strings.Join(lost, "; ") + "."
}

func (wait CrewWait) LineToAsk(key SeatKey, hasPastRequests bool) string {
	crew := wait.Move.Crew
	line := fmt.Sprintf("A change of your crew %q waits until you are ready. %s Finish what is in progress, then run: odea crew ready %d.", crew.Name, wait.whatGoes(key, hasPastRequests), crew.ID)
	if !wait.Move.IsRemoval && !wait.Move.takesSeat(key) {
		line += " One session of your seat is enough."
	}
	return line
}

func (wait CrewWait) PlacesToTellAgain(former CrewMove) []SeatPlace {
	return slices.DeleteFunc(slices.Clone(wait.Places), func(place SeatPlace) bool {
		_, known := wait.askedOf(place)
		return !known || !place.IsAwake || wait.Move.takesSameAs(former, place.Seat)
	})
}

func (wait CrewWait) LineToTellAgain(place SeatPlace, hasPastRequests bool) string {
	seat, _ := wait.awaited(place.Seat)
	if !seat.isReady() && !wait.isReady(place) {
		return "The change that waited in your crew was replaced by another one. " + wait.LineToAsk(place.Seat, hasPastRequests)
	}
	return fmt.Sprintf("The change that waited in your crew %q was replaced by another one, which takes no more from you. %s It was already said that you are ready: nothing more to do.",
		wait.Move.Crew.Name, wait.whatGoes(place.Seat, hasPastRequests))
}

func (wait CrewWait) LineToUnask() string {
	return fmt.Sprintf("The change that waited for you in the crew %q was replaced, and takes nothing from your seat: you no longer have to say that you are ready.", wait.Move.Crew.Name)
}

func (wait CrewWait) LineToCancelRemoval() string {
	return fmt.Sprintf("The dissolution that waited in the crew %q was cancelled: you no longer have to say that you are ready.", wait.Move.Crew.Name)
}
