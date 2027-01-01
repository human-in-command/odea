package domain

import "slices"

func (plan StructurePlan) seat(key SeatKey) (Seat, bool) {
	index := slices.IndexFunc(plan.Seats, func(seat Seat) bool { return seat.Key == key })
	if index < 0 {
		return Seat{}, false
	}
	return plan.Seats[index], true
}

func (plan StructurePlan) NameOfSeat(key SeatKey) string {
	seat, _ := plan.seat(key)
	return seat.Name
}

func (plan StructurePlan) seatsAbove(key SeatKey) []SeatKey {
	var above []SeatKey
	seat, known := plan.seat(key)
	for known && seat.Above != "" && !slices.Contains(above, seat.Above) {
		above = append(above, seat.Above)
		seat, known = plan.seat(seat.Above)
	}
	return above
}

func (plan StructurePlan) isAbove(upper, lower SeatKey) bool {
	return slices.Contains(plan.seatsAbove(lower), upper)
}

func (plan StructurePlan) threadOf(thread CrewThread) PlanThread {
	if thread.isStanding() {
		return findPlanThread(plan.Threads, thread.Key)
	}
	return findPlanThread(plan.Templates, thread.Key)
}

func findPlanThread(threads []PlanThread, key PlanThreadKey) PlanThread {
	index := slices.IndexFunc(threads, func(thread PlanThread) bool { return thread.Key == key })
	if index < 0 {
		return PlanThread{}
	}
	return threads[index]
}

func (thread PlanThread) lists(member CrewMember) bool {
	if member.Party == PlanPartySeat {
		return thread.hasSeat(member.Seat)
	}
	return thread.hasParty(member.Party)
}

func (thread PlanThread) presentSeats() []SeatKey {
	var seats []SeatKey
	for _, participant := range thread.Participants {
		if participant.Party == PlanPartySeat && participant.Entry == PlanParticipantPresent {
			seats = append(seats, participant.Seat)
		}
	}
	return seats
}

func (thread PlanThread) ParticipatingSeats() []SeatKey {
	var seats []SeatKey
	for _, participant := range thread.Participants {
		if participant.Party == PlanPartySeat && participant.Seat != "" && !slices.Contains(seats, participant.Seat) {
			seats = append(seats, participant.Seat)
		}
	}
	return seats
}

func (plan StructurePlan) ThreadParticipatingSeats(origin CrewThreadOrigin) []SeatKey {
	var thread PlanThread
	switch origin.Kind {
	case StructureObjectThread:
		if !origin.IsKept {
			return nil
		}
		thread = findPlanThread(plan.Threads, origin.Key)
	case StructureObjectTemplate:
		thread = findPlanThread(plan.Templates, origin.Key)
	default:
		return nil
	}
	if thread.Key == "" {
		return nil
	}
	return thread.ParticipatingSeats()
}

func (opening *SeatThreadOpening) lists(template PlanThreadKey) bool {
	return opening != nil && slices.ContainsFunc(opening.Templates, func(entry SeatThreadTemplate) bool {
		return entry.Template == template
	})
}

func (opening *SeatThreadOpening) opensFor(party PlanParty) bool {
	return opening != nil && slices.ContainsFunc(opening.OnRequestOf, func(requester SeatThreadRequester) bool {
		return requester.party() == party
	})
}

func (opening *SeatThreadOpening) isNever() bool {
	return opening != nil && opening.Total != nil && !opening.Total.Unlimited && opening.Total.AtMost == 0
}
