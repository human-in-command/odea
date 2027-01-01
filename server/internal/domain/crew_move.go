package domain

import (
	"fmt"
	"slices"
	"strings"

	"odea/shared/apiv3"
)

type CrewMove struct {
	Crew   CrewAtWork
	Before StructureSnapshot
	After  StructureSnapshot
}

func (move CrewMove) KeptSeats() []SeatKey {
	kept := make([]SeatKey, 0, len(move.After.Structure.Plan.Seats))
	for _, seat := range move.After.Structure.Plan.Seats {
		kept = append(kept, seat.Key)
	}
	return kept
}

func (move CrewMove) heldSeatsToBeReady() []string {
	var held []string
	for _, ready := range CompareStructures(move.Before, move.After).Ready {
		if move.Crew.Held[ready.Seat] > 0 {
			seat, _ := move.Before.Structure.Plan.seat(ready.Seat)
			held = append(held, fmt.Sprintf("%q", seat.Name))
		}
	}
	return held
}

func (move CrewMove) LinesToSeats() map[SeatKey]string {
	lines := map[SeatKey]string{}
	for _, former := range move.Before.Structure.Plan.Seats {
		next, kept := move.After.Structure.Plan.seat(former.Key)
		switch {
		case !kept:
			lines[former.Key] = fmt.Sprintf("You no longer hold the seat %q of the crew %q. Its brief and its limits no longer apply to you. Go on with your task.",
				former.Name, move.Crew.Name)
		case strings.TrimSpace(former.Brief) == strings.TrimSpace(next.Brief):
		case strings.TrimSpace(next.Brief) == "":
			lines[former.Key] = fmt.Sprintf("The brief of your seat %q was removed: it no longer applies.", next.Name)
		default:
			lines[former.Key] = fmt.Sprintf("The brief of your seat %q changed. This one replaces it:\n%s",
				next.Name, FillCrewName(strings.TrimSpace(next.Brief), move.Crew.Name))
		}
	}
	return lines
}

func CheckCrewMoves(moves []CrewMove, isConfirmed bool) *Refusal {
	if isConfirmed {
		return nil
	}
	var concerned []string
	for _, move := range moves {
		if held := move.heldSeatsToBeReady(); len(held) > 0 {
			concerned = append(concerned, fmt.Sprintf("crew %q: %s", move.Crew.Name, strings.Join(held, ", ")))
		}
	}
	if len(concerned) == 0 {
		return nil
	}
	slices.Sort(concerned)
	return Conflict(apiv3.CodeConfirmationRequired,
		fmt.Sprintf("This takes something away from seats that are held now (%s).", strings.Join(concerned, "; ")),
		"Wait until their sessions have finished, or confirm that it applies now (apply_now=true). A session that loses its seat goes on without its brief and its limits.")
}
