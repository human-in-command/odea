package domain

import (
	"fmt"
	"slices"
)

const planKeyAdvice = "Use at most 40 lowercase letters, digits and single inner hyphens, with at least one letter."

func ValidateStructurePlan(plan StructurePlan) *Refusal {
	if refusal := validatePlanBounds(plan); refusal != nil {
		return refusal
	}
	seats := make(map[SeatKey]Seat, len(plan.Seats))
	for _, seat := range plan.Seats {
		if _, taken := seats[seat.Key]; taken {
			return seatRefusal(seat.Key, SeatConstraintPlace, fmt.Sprintf("Two seats have the key %q.", seat.Key),
				"Give each seat its own key.")
		}
		seats[seat.Key] = seat
	}
	if refusal := validateSeatTree(plan.Seats, seats); refusal != nil {
		return refusal
	}
	templates := make(map[PlanThreadKey]bool, len(plan.Templates))
	for _, template := range plan.Templates {
		templates[template.Key] = true
	}
	for _, seat := range plan.Seats {
		if refusal := validateSeat(seat, templates); refusal != nil {
			return refusal
		}
	}
	if refusal := validatePlanThreads(plan, seats); refusal != nil {
		return refusal
	}
	if refusal := validateTemplateOpeners(plan); refusal != nil {
		return refusal
	}
	return validateSharedThreads(plan)
}

func validateSeatTree(ordered []Seat, seats map[SeatKey]Seat) *Refusal {
	var tops []SeatKey
	for _, seat := range ordered {
		if seat.Above == "" {
			tops = append(tops, seat.Key)
			continue
		}
		if _, known := seats[seat.Above]; !known {
			return seatRefusal(seat.Key, SeatConstraintPlace,
				fmt.Sprintf("Seat %q is placed under %q, which is not a seat of this plan.", seat.Key, seat.Above),
				"Place it under a seat of the plan, or under the owner.")
		}
	}
	switch {
	case len(tops) == 0:
		return planRefusal("structure", "", string(SeatConstraintPlace), "No seat is placed under the owner.",
			"Leave exactly one seat without a seat above.")
	case len(tops) > 1:
		return seatRefusal(tops[1], SeatConstraintPlace,
			fmt.Sprintf("Seats %q and %q are both placed under the owner.", tops[0], tops[1]),
			"Keep one top seat and place the other under a seat of the plan.")
	}
	return validateSeatLoops(ordered, seats)
}

func validateSeatLoops(ordered []Seat, seats map[SeatKey]Seat) *Refusal {
	for _, seat := range ordered {
		var path []SeatKey
		for key := seat.Key; key != ""; key = seats[key].Above {
			if start := slices.Index(path, key); start >= 0 {
				return seatRefusal(key, SeatConstraintPlace,
					fmt.Sprintf("These seats are placed under each other in a loop: %q.", path[start:]),
					"Place one of them under a seat outside the loop.")
			}
			path = append(path, key)
		}
	}
	return nil
}

func validateSharedThreads(plan StructurePlan) *Refusal {
	for _, seat := range plan.Seats {
		above := PlanParticipant{Party: PlanPartySeat, Seat: seat.Above}
		whom := fmt.Sprintf("seat %q", seat.Above)
		if seat.Above == "" {
			above, whom = PlanParticipant{Party: PlanPartyOwner}, "the owner"
		}
		shared := slices.ContainsFunc(plan.Threads, func(thread PlanThread) bool {
			return thread.hasPresent(PlanParticipant{Party: PlanPartySeat, Seat: seat.Key}) && thread.hasPresent(above)
		})
		if !shared {
			return seatRefusal(seat.Key, SeatConstraintPlace,
				fmt.Sprintf("Seat %q shares no standing thread with %s.", seat.Key, whom),
				"Add a standing thread where both are present from the start.")
		}
	}
	return nil
}
