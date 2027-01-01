package domain

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"odea/shared/apiv3"
)

const answerForSeatAfterDelays = 2

type CrewWait struct {
	Move   CrewMove
	Places []SeatPlace
	Asked  []SeatReadiness
}

func (wait CrewWait) placesOf(key SeatKey) []SeatPlace {
	return slices.DeleteFunc(slices.Clone(wait.Places), func(place SeatPlace) bool { return place.Seat != key })
}

func (wait CrewWait) askedOf(place SeatPlace) (SeatReadiness, bool) {
	index := slices.IndexFunc(wait.Asked, func(asked SeatReadiness) bool { return asked.HoldID == place.HoldID && asked.Seat == place.Seat })
	if index < 0 {
		return SeatReadiness{}, false
	}
	return wait.Asked[index], true
}

func (wait CrewWait) isReady(place SeatPlace) bool {
	asked, known := wait.askedOf(place)
	return known && asked.ReadyAt != nil
}

func (wait CrewWait) Seats() []AwaitedSeat {
	var seats []AwaitedSeat
	for _, ready := range CompareStructures(wait.Move.Before, wait.Move.After).Ready {
		places := wait.placesOf(ready.Seat)
		if len(places) == 0 {
			continue
		}
		seat, _ := wait.Move.Before.Structure.Plan.seat(ready.Seat)
		awaited := AwaitedSeat{Seat: seat.Key, Name: seat.Name, Sessions: ready.Sessions, Expected: len(places)}
		for _, place := range places {
			if wait.isReady(place) {
				awaited.Ready++
			}
		}
		if ready.Sessions == StructureReadyOneSession {
			awaited.Ready, awaited.Expected = 0, 1
			if slices.ContainsFunc(wait.Asked, func(asked SeatReadiness) bool { return asked.Seat == seat.Key && asked.ReadyAt != nil }) {
				awaited.Ready = 1
			}
		}
		seats = append(seats, awaited)
	}
	return seats
}

func (wait CrewWait) IsOver() bool {
	return !slices.ContainsFunc(wait.Seats(), func(seat AwaitedSeat) bool { return !seat.isReady() })
}

func (wait CrewWait) awaited(key SeatKey) (AwaitedSeat, bool) {
	seats := wait.Seats()
	index := slices.IndexFunc(seats, func(seat AwaitedSeat) bool { return seat.Seat == key })
	if index < 0 {
		return AwaitedSeat{}, false
	}
	return seats[index], true
}

func (wait CrewWait) PlacesToAsk() []SeatPlace {
	var places []SeatPlace
	for _, seat := range wait.Seats() {
		if seat.isReady() {
			continue
		}
		for _, place := range wait.placesOf(seat.Seat) {
			if _, known := wait.askedOf(place); place.IsAwake && !known {
				places = append(places, place)
			}
		}
	}
	return places
}

func (wait CrewWait) AskedStillValid(next CrewMove) []SeatReadiness {
	return slices.DeleteFunc(slices.Clone(wait.Asked), func(asked SeatReadiness) bool {
		return len(next.lossesOf(asked.Seat)) == 0 || !next.takesNoMoreThan(wait.Move, asked.Seat)
	})
}

func (wait CrewWait) SeatsNoLongerAsked(next CrewMove) []SeatKey {
	var freed []SeatKey
	for _, asked := range wait.Asked {
		if len(next.lossesOf(asked.Seat)) == 0 && !slices.Contains(freed, asked.Seat) {
			freed = append(freed, asked.Seat)
		}
	}
	return freed
}

func (wait CrewWait) answeredForFrom(seat AwaitedSeat, now time.Time) time.Time {
	var from time.Time
	plan := wait.Move.Before.Structure.Plan
	planned, _ := plan.seat(seat.Seat)
	within := planned.AnswerWithin
	if within == 0 {
		within = SeatAnswerWithinDefault
	}
	for _, place := range wait.placesOf(seat.Seat) {
		if !place.IsAwake || wait.isReady(place) {
			continue
		}
		asked, known := wait.askedOf(place)
		if !known {
			asked.AskedAt = now
		}
		until := asked.AskedAt.Add(answerForSeatAfterDelays * time.Duration(within))
		isLater := seat.Sessions == StructureReadyEverySession && until.After(from)
		isSooner := seat.Sessions == StructureReadyOneSession && until.Before(from)
		if from.IsZero() || isLater || isSooner {
			from = until
		}
	}
	return from
}

func (wait CrewWait) CheckReady(caller StructureCaller, key SeatKey, now time.Time) *Refusal {
	plan := wait.Move.Before.Structure.Plan
	planned, known := plan.seat(key)
	if !known {
		return SeatNotOfCrew(key)
	}
	isOwn := key == caller.Seat
	if !isOwn && !plan.isAbove(caller.Seat, key) {
		return Forbidden(apiv3.CodeAccessDenied, fmt.Sprintf("Only a seat above %q answers for it.", planned.Name),
			"Say it for your own seat, without --seat.")
	}
	seat, isAwaited := wait.awaited(key)
	if !isAwaited {
		return Conflict(apiv3.CodeAlreadyDone, fmt.Sprintf("The change that waits asks nothing of the seat %q.", planned.Name), "Nothing to do.")
	}
	if seat.isReady() {
		return Conflict(apiv3.CodeAlreadyDone, fmt.Sprintf("The seat %q already said that it is ready.", planned.Name), "Nothing to do: the change waits for other seats.")
	}
	if isOwn {
		for _, place := range wait.placesAnswered(caller, key) {
			if wait.isReady(place) {
				return Conflict(apiv3.CodeAlreadyDone, "You already said that you are ready.", "Nothing to do: the change waits for other sessions.")
			}
		}
		return nil
	}
	if from := wait.answeredForFrom(seat, now); from.After(now) {
		return Forbidden(apiv3.CodeAccessDenied, fmt.Sprintf("The seat %q still has time to answer: you may answer for it from %s.", planned.Name, from.UTC().Format(time.RFC3339)),
			"Wait until then. The owner may apply the change now.").WithDetail("from", from.UTC())
	}
	return nil
}

func (wait CrewWait) placesAnswered(caller StructureCaller, key SeatKey) []SeatPlace {
	places := wait.placesOf(key)
	if key != caller.Seat {
		return places
	}
	return slices.DeleteFunc(places, func(place SeatPlace) bool { return !slices.Contains(caller.Sessions, place.SessionID) })
}

func (wait CrewWait) SayReady(caller StructureCaller, key SeatKey, saidBy *int64, now time.Time) []SeatReadiness {
	var said []SeatReadiness
	for _, place := range wait.placesAnswered(caller, key) {
		asked, known := wait.askedOf(place)
		if !known {
			asked = SeatReadiness{HoldID: place.HoldID, Seat: key, AskedAt: now}
		}
		if asked.ReadyAt == nil {
			asked.ReadyAt, asked.SaidBy = &now, saidBy
		}
		said = append(said, asked)
	}
	return said
}

func (wait CrewWait) SessionsAnswered(caller StructureCaller, key SeatKey) []int64 {
	return sessionsOf(wait.placesAnswered(caller, key))
}

func (wait CrewWait) SessionsIn(key SeatKey) []int64 { return sessionsOf(wait.placesOf(key)) }

func sessionsOf(places []SeatPlace) []int64 {
	var sessions []int64
	for _, place := range places {
		if place.SessionID != 0 {
			sessions = append(sessions, place.SessionID)
		}
	}
	return sessions
}

func (wait CrewWait) ThreadsLeft(key SeatKey) []PlanThreadKey {
	var left []PlanThreadKey
	for _, loss := range wait.Move.lossesOf(key) {
		isOwn := loss.Participant.Party == "" || (loss.Participant.Party == PlanPartySeat && loss.Participant.Seat == key)
		if loss.Thread != "" && isOwn {
			left = append(left, loss.Thread)
		}
	}
	return left
}

func (wait CrewWait) IsOfCaller(caller StructureCaller) *Refusal {
	if caller.CrewID == wait.Move.Crew.ID && caller.Seat != "" {
		return nil
	}
	return Forbidden(apiv3.CodeAccessDenied, "You hold no seat in this crew.", "Only a seat of the crew says that it is ready.")
}

func (wait CrewWait) LineToAsk(key SeatKey) string {
	before := wait.Move.Before.Structure.Plan
	seat, _ := before.seat(key)
	crew := wait.Move.Crew
	head := fmt.Sprintf("A change of your crew %q waits until you are ready. ", crew.Name)
	command := fmt.Sprintf("Finish what is in progress, then run: odea crew ready %d.", crew.ID)
	switch {
	case wait.Move.IsRemoval:
		return head + "The crew is removed: you go on with your task, without its brief and its limits, and its threads stay open. " + command
	case wait.Move.takesSeat(key):
		return head + fmt.Sprintf("Your seat %q is removed: once the change applies, your open requests go to the seat above and your session is stopped. ", seat.Name) + command
	}
	var lost []string
	for _, loss := range wait.Move.lossesOf(key) {
		thread := findPlanThread(before.Threads, loss.Thread)
		name := FillCrewName(thread.Name, crew.Name)
		switch {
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
	return head + "What goes: " + strings.Join(lost, "; ") + ". " + command + " One session of your seat is enough."
}

func (wait CrewWait) LineToUnask() string {
	return fmt.Sprintf("The change that waited for you in the crew %q was replaced, and takes nothing from your seat: you no longer have to say that you are ready.", wait.Move.Crew.Name)
}
