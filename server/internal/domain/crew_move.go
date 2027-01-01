package domain

import (
	"fmt"
	"slices"
	"strings"

	"odea/shared/apiv3"
)

type CrewMove struct {
	Crew          CrewAtWork
	Before        StructureSnapshot
	After         StructureSnapshot
	IsReplacement bool
	Mode          CrewMode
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
			lines[former.Key] = fmt.Sprintf("You no longer hold the seat %q of the crew %q. Its brief and its limits no longer apply to you. Go on with your task.",
				former.Name, move.Crew.Name)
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

func (caller StructureCaller) AskMoves(moves []CrewMove) StructureAnswer {
	if refusal := caller.CheckCrewMoves(moves, false); refusal != nil && !caller.IsOwner {
		return askOwner(refusal.Why)
	}
	return allowGesture(StructureReasonForeseen)
}

func (caller StructureCaller) CheckCrewMoves(moves []CrewMove, isConfirmed bool) *Refusal {
	if caller.IsOwner && isConfirmed {
		return nil
	}
	concerned := []CrewHeldSeats{}
	var described []string
	hidden := 0
	for _, move := range moves {
		for _, held := range HeldSeatsOf([]CrewMove{move}) {
			if !caller.Sees(move.Crew) {
				hidden++
				continue
			}
			concerned, described = append(concerned, held), append(described, held.describe())
		}
	}
	if hidden > 0 {
		described = append(described, fmt.Sprintf("crews you may not see: %d", hidden))
	}
	if len(described) == 0 {
		return nil
	}
	why := fmt.Sprintf("This takes something away from seats that are held now (%s).", strings.Join(described, "; "))
	if !caller.IsOwner {
		return Forbidden(apiv3.CodeNotOwner, why+" Only the owner applies it while they are held.",
			"Wait until their sessions have finished, or tell the owner, who may apply it now.").WithDetail(heldSeatsDetail, concerned)
	}
	return Conflict(apiv3.CodeConfirmationRequired, why,
		"Wait until their sessions have finished, or confirm that it applies now (confirm=true). A session that loses its seat goes on without its brief and its limits.").
		WithDetail(heldSeatsDetail, concerned)
}
