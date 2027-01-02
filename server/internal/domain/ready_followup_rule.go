package domain

import (
	"slices"
	"time"
)

func (wait CrewWait) FollowReady(kept []ReadyWait, pauses map[int64]OwnerPause, now time.Time) []ReadyFollowup {
	var followups []ReadyFollowup
	for _, seat := range wait.Seats() {
		if seat.isReady() {
			continue
		}
		ready := ReadyWait{SeatWait: SeatWait{Seat: seat.Seat}, For: seat.Seat}
		if index := slices.IndexFunc(kept, func(known ReadyWait) bool { return known.For == seat.Seat }); index >= 0 {
			ready = kept[index]
		}
		if followup := wait.followSeat(seat, ready, pauses, now); followup.Step != SeatWaitNothing || len(followup.Tell) > 0 {
			followups = append(followups, followup)
		}
	}
	return followups
}

func (wait CrewWait) followSeat(seat AwaitedSeat, ready ReadyWait, pauses map[int64]OwnerPause, now time.Time) ReadyFollowup {
	if ready.Seat == "" {
		return ReadyFollowup{Step: SeatWaitNothing, Wait: ready}
	}
	places, isOwn := wait.placesPending(ready.Seat), ready.Seat == ready.For
	if isOwn {
		ready.AskedAt = wait.askedSince(seat, now)
		if ready.AskedAt.After(ready.RemindedAt) {
			ready.RemindedAt = time.Time{}
		}
		ready.Told = lineagesOf(places)
	} else {
		places = wait.placesAwake(ready.Seat)
	}
	wasTold := slices.ContainsFunc(places, func(place SeatPlace) bool { return slices.Contains(ready.Told, place.Lineage) })
	paused := ready.pausedBy(ready.Told, pauses)
	step := wait.Move.Before.Structure.Plan.NextWaitStep(paused, now)
	switch {
	case len(places) == 0, step == SeatWaitMoveUp:
		return wait.moveReadyUp(ready, len(places) > 0, now)
	case step == SeatWaitRemind:
		ready.RemindedAt = now
		return ReadyFollowup{Step: step, Tell: withoutPaused(places, pauses), WasAsked: true, Wait: ready}
	case !wasTold:
		return ReadyFollowup{Step: step, Tell: places, WasAsked: true, Wait: ready}
	}
	return ReadyFollowup{Step: step, Wait: ready}
}

func (wait CrewWait) moveReadyUp(ready ReadyWait, wasAsked bool, now time.Time) ReadyFollowup {
	receiver, places := RequestReceiver{CrewMember: CrewMember{Party: PlanPartyOwner}}, []SeatPlace(nil)
	for _, above := range wait.Move.Before.Structure.Plan.seatsAbove(ready.Seat) {
		if awake := wait.placesAwake(above); len(awake) > 0 && !slices.Contains(ready.LeftSeats, above) {
			receiver, places = RequestReceiver{CrewMember: CrewMember{Party: PlanPartySeat, Seat: above}}, awake
			break
		}
	}
	return ReadyFollowup{Step: SeatWaitMoveUp, Tell: places, WasAsked: wasAsked, Wait: ReadyWait{SeatWait: ready.PassedTo(receiver, now), For: ready.For}}
}

func (wait CrewWait) placesAwake(key SeatKey) []SeatPlace {
	return slices.DeleteFunc(wait.placesOf(key), func(place SeatPlace) bool { return !place.IsAwake })
}

func withoutPaused(places []SeatPlace, pauses map[int64]OwnerPause) []SeatPlace {
	return slices.DeleteFunc(slices.Clone(places), func(place SeatPlace) bool { return pauses[place.Lineage].IsWaiting })
}

func lineagesOf(places []SeatPlace) []int64 {
	lineages := make([]int64, 0, len(places))
	for _, place := range places {
		lineages = append(lineages, place.Lineage)
	}
	return lineages
}

func (followup ReadyFollowup) Lineages() []int64 { return lineagesOf(followup.Tell) }

func (followup ReadyFollowup) IsToItsSeat() bool { return followup.Wait.Seat == followup.Wait.For }
