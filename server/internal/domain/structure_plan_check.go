package domain

import (
	"fmt"
	"slices"
)

const planKeyAdvice = "Use at most 40 lowercase letters, digits and single inner hyphens, with at least one letter."

func ValidateStructurePlan(plan StructurePlan) *Refusal {
	var problems planProblems
	reviewStructurePlan(&problems, plan)
	return problems.first
}

func reviewStructurePlan(problems *planProblems, plan StructurePlan) {
	if refusal := validatePlanBounds(plan); refusal != nil {
		problems.addWrong(refusal)
		return
	}
	seats := make(map[SeatKey]Seat, len(plan.Seats))
	for _, seat := range plan.Seats {
		if _, taken := seats[seat.Key]; taken {
			problems.addWrong(seatRefusal(PlanProblemSeatKeyTaken, seat.Key, SeatConstraintPlace, fmt.Sprintf("Two seats have the key %q.", seat.Key),
				"Give each seat its own key."))
		}
		seats[seat.Key] = seat
	}
	reviewSeatTree(problems, plan.Seats, seats)
	templates := make(map[PlanThreadKey]bool, len(plan.Templates))
	for _, template := range plan.Templates {
		templates[template.Key] = true
	}
	for _, seat := range plan.Seats {
		reviewSeat(problems, seat, templates)
	}
	reviewPlanThreads(problems, plan, seats)
	problems.addUnfinished(validateTemplateOpeners(plan))
	problems.addUnfinished(validateSharedThreads(plan))
}

func reviewSeatTree(problems *planProblems, ordered []Seat, seats map[SeatKey]Seat) {
	var tops []SeatKey
	for _, seat := range ordered {
		if seat.Above == "" {
			tops = append(tops, seat.Key)
			continue
		}
		if _, known := seats[seat.Above]; !known {
			problems.addWrong(seatRefusal(PlanProblemSeatAboveUnknown, seat.Key, SeatConstraintPlace,
				fmt.Sprintf("Seat %q is placed under %q, which is not a seat of this plan.", seat.Key, seat.Above),
				"Place it under a seat of the plan, or under the owner.").alsoNamingSeats(seat.Above))
		}
	}
	switch {
	case len(tops) == 0:
		problems.addUnfinished(planRefusal(PlanProblemNoTopSeat, "structure", "", string(SeatConstraintPlace), "No seat is placed under the owner.",
			"Leave exactly one seat without a seat above."))
	case len(tops) > 1:
		problems.addUnfinished(seatRefusal(PlanProblemTwoTopSeats, tops[1], SeatConstraintPlace,
			fmt.Sprintf("Seats %q and %q are both placed under the owner.", tops[0], tops[1]),
			"Keep one top seat and place the other under a seat of the plan.").alsoNamingSeats(tops[0]))
	}
	problems.addWrong(validateSeatLoops(ordered, seats))
}

func validateSeatLoops(ordered []Seat, seats map[SeatKey]Seat) *Refusal {
	for _, seat := range ordered {
		var path []SeatKey
		for key := seat.Key; key != ""; key = seats[key].Above {
			if start := slices.Index(path, key); start >= 0 {
				return seatRefusal(PlanProblemSeatLoop, key, SeatConstraintPlace,
					fmt.Sprintf("These seats are placed under each other in a loop: %q.", path[start:]),
					"Place one of them under a seat outside the loop.").alsoNamingSeats(path[start+1:]...)
			}
			path = append(path, key)
		}
	}
	return nil
}

func validateSharedThreads(plan StructurePlan) *Refusal {
	for _, seat := range plan.Seats {
		above, others := PlanParticipant{Party: PlanPartySeat, Seat: seat.Above}, []SeatKey{seat.Above}
		code, whom := PlanProblemSeatApartFromSeatAbove, fmt.Sprintf("seat %q", seat.Above)
		if seat.Above == "" {
			above, others = PlanParticipant{Party: PlanPartyOwner}, nil
			code, whom = PlanProblemSeatApartFromOwner, "the owner"
		}
		shared := slices.ContainsFunc(plan.Threads, func(thread PlanThread) bool {
			return thread.hasPresent(PlanParticipant{Party: PlanPartySeat, Seat: seat.Key}) && thread.hasPresent(above)
		})
		if !shared {
			return seatRefusal(code, seat.Key, SeatConstraintPlace,
				fmt.Sprintf("Seat %q shares no standing thread with %s.", seat.Key, whom),
				"Add a standing thread where both are present from the start.").alsoNamingSeats(others...)
		}
	}
	return nil
}
