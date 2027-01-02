package domain

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
)

type CrewMove struct {
	Crew          CrewAtWork
	Before        StructureSnapshot
	After         StructureSnapshot
	IsReplacement bool
	IsRemoval     bool
	Mode          CrewMode
	TakenOver     map[SeatKey]int
	Linked        []PlanThreadKey
	ClosedLinked  []PlanThreadKey
}

func (move CrewMove) WithLinkedThreads(known []CrewThreadOrigin) CrewMove {
	move.Linked, move.ClosedLinked = nil, nil
	for _, origin := range known {
		if origin.Kind == StructureObjectThread && origin.IsKept && origin.LinkedAt != nil {
			move.Linked = append(move.Linked, origin.Key)
			if origin.IsClosed {
				move.ClosedLinked = append(move.ClosedLinked, origin.Key)
			}
		}
	}
	return move
}

func (move CrewMove) staysOpen(key PlanThreadKey) bool {
	return slices.Contains(move.Linked, key) && findPlanThread(move.After.Structure.Plan.Threads, key).Key == ""
}

func ThreadsStayingOpen(moves []CrewMove) []string {
	names := []string{}
	for _, move := range moves {
		for _, thread := range move.Before.Structure.Plan.Threads {
			if move.staysOpen(thread.Key) && !slices.Contains(move.ClosedLinked, thread.Key) {
				names = append(names, FillCrewName(thread.Name, move.Crew.Name))
			}
		}
	}
	return names
}

func (move CrewMove) NextMode() CrewMode {
	if move.Mode == "" {
		return move.Crew.Mode
	}
	return move.Mode
}

func (move CrewMove) KeptSeats() []SeatKey {
	kept := make([]SeatKey, 0, len(move.After.Structure.Plan.Seats))
	for _, seat := range move.After.Structure.Plan.Seats {
		kept = append(kept, seat.Key)
	}
	return kept
}

func (move CrewMove) SeatsToStop() []SeatKey {
	var stopped []SeatKey
	for _, seat := range move.Before.Structure.Plan.Seats {
		if move.takesSeat(seat.Key) {
			stopped = append(stopped, seat.Key)
		}
	}
	return stopped
}

func (move CrewMove) takesSeat(key SeatKey) bool {
	_, kept := move.After.Structure.Plan.seat(key)
	return !kept
}

func (move CrewMove) SeatToCountFor(key SeatKey) SeatKey {
	for _, above := range move.Before.Structure.Plan.seatsAbove(key) {
		if !move.takesSeat(above) {
			return above
		}
	}
	return ""
}

func (move CrewMove) ApproverInstead(asked CrewMember) CrewMember {
	if asked.Party != PlanPartySeat || !move.takesSeat(asked.Seat) {
		return asked
	}
	if above := move.SeatToCountFor(asked.Seat); above != "" {
		return CrewMember{Party: PlanPartySeat, Seat: above}
	}
	return CrewMember{Party: PlanPartyOwner}
}

func (move CrewMove) ReceiversOf(key SeatKey, loads []SeatPlaceLoad) []SeatPlaceLoad {
	var receivers []SeatPlaceLoad
	for _, above := range move.Before.Structure.Plan.seatsAbove(key) {
		if move.takesSeat(above) {
			continue
		}
		held := slices.DeleteFunc(slices.Clone(loads), func(load SeatPlaceLoad) bool { return load.Seat != above || load.SessionID == 0 })
		slices.SortStableFunc(held, func(one, other SeatPlaceLoad) int { return cmp.Compare(one.OpenRequests, other.OpenRequests) })
		receivers = append(receivers, held...)
	}
	return receivers
}

func (move CrewMove) heldSeatsToBeReady() []CrewHeldSeat {
	var held []CrewHeldSeat
	for _, ready := range CompareStructures(move.Before, move.After).Ready {
		if sessions := move.Crew.Held[ready.Seat]; sessions > 0 {
			seat, _ := move.Before.Structure.Plan.seat(ready.Seat)
			held = append(held, CrewHeldSeat{Key: seat.Key, Name: seat.Name, Sessions: sessions})
		}
	}
	return held
}

func (move CrewMove) LinesToSeats(holders map[SeatKey][]string, human WelcomeAskHuman) map[SeatKey]string {
	lines := map[SeatKey]string{}
	_, humanName := welcomeHumanNames(human)
	for _, former := range move.Before.Structure.Plan.Seats {
		next, kept := move.After.Structure.Plan.seat(former.Key)
		if !kept {
			lines[former.Key] = move.LineToStoppedSeat(former.Key)
			continue
		}
		changed := move.changesOfSeat(former, next, holders, humanName)
		if len(changed) > 0 && move.IsReplacement {
			changed = slices.Insert(changed, 0, fmt.Sprintf("Your crew %q now follows the structure %q.", move.Crew.Name, move.After.Structure.Name))
		}
		if len(changed) > 0 {
			lines[former.Key] = strings.Join(changed, "\n")
		}
	}
	return lines
}

func (move CrewMove) LineToStoppedSeat(key SeatKey) string {
	if move.IsRemoval {
		return fmt.Sprintf("Your crew %q was dissolved: your session is being stopped.", move.Crew.Name)
	}
	name := move.Before.Structure.Plan.NameOfSeat(key)
	passed := ""
	if count := move.TakenOver[key]; count > 0 {
		passed = welcomeCounted(count, "open request") + " went to a seat above, and "
	}
	return fmt.Sprintf("Your seat %q left the structure of the crew %q: %syour session is being stopped.", name, move.Crew.Name, passed)
}

func (move CrewMove) LineToFreedSeat(key SeatKey) string {
	name := move.Before.Structure.Plan.NameOfSeat(key)
	return fmt.Sprintf("You no longer hold the seat %q of the crew %q. Its brief and its limits no longer apply to you. Go on with your task.",
		name, move.Crew.Name)
}

func (move CrewMove) changesOfSeat(former, next Seat, holders map[SeatKey][]string, humanName string) []string {
	before := &WelcomeSeat{Crew: move.Crew.Name, Plan: move.Before.Structure.Plan, Seat: former.Key, Holders: holders}
	after := &WelcomeSeat{Crew: move.Crew.Name, Plan: move.After.Structure.Plan, Seat: next.Key, Holders: holders}
	var changed []string
	if former.Name != next.Name {
		changed = append(changed, fmt.Sprintf("Your seat %q is now called %q.", former.Name, next.Name))
	}
	if limits := welcomeSeatLimits(next, after, humanName); !slices.Equal(limits, welcomeSeatLimits(former, before, humanName)) {
		changed = append(changed, fmt.Sprintf("The limits of your seat %q changed. They are now: %s.", next.Name, strings.Join(limits, " · ")))
	}
	if next.isOpenToOutside() && !former.isOpenToOutside() {
		changed = append(changed, welcomeSeatOutside)
	}
	if above := welcomeSeatAbove(after, humanName); above != welcomeSeatAbove(before, humanName) {
		changed = append(changed, "What is above your seat changed. "+above)
	}
	switch brief := strings.TrimSpace(next.Brief); {
	case brief == strings.TrimSpace(former.Brief):
	case brief == "":
		changed = append(changed, fmt.Sprintf("The brief of your seat %q was removed: it no longer applies.", next.Name))
	default:
		changed = append(changed, fmt.Sprintf("The brief of your seat %q changed. This one replaces it:\n%s", next.Name, FillCrewName(brief, move.Crew.Name)))
	}
	return changed
}

func HeldSeatsOf(moves []CrewMove) []CrewHeldSeats {
	every := []CrewHeldSeats{}
	for _, move := range moves {
		if seats := move.heldSeatsToBeReady(); len(seats) > 0 {
			every = append(every, CrewHeldSeats{CrewID: move.Crew.ID, CrewName: move.Crew.Name, Seats: seats})
		}
	}
	return every
}
