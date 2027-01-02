package domain

import (
	"fmt"
	"strings"
)

func (situation CrewSituation) refuseFixed(requester CrewMember, ground StructureGround, why string) StructureAnswer {
	return refuseGesture(StructureReasonForbidden, ground, why, situation.changeOrTellAbove(requester))
}

func (situation CrewSituation) refuseLimit(requester CrewMember, ground StructureGround, why string) StructureAnswer {
	if requester.Party == PlanPartyOutside {
		return refuseGesture(StructureReasonLimitReached, ground, "No other thread can be opened there now.", outsideWaits)
	}
	return refuseGesture(StructureReasonLimitReached, ground, why, situation.changeOrTellAbove(requester))
}

const outsideWaits = "Try again later, or reply in a thread you already take part in."

func (situation CrewSituation) changeOrTellAbove(requester CrewMember) string {
	return fmt.Sprintf("Propose a change to the structure, or tell %s.", situation.tellAbove(requester).describe())
}

func (situation CrewSituation) tellAbove(requester CrewMember) CrewMember {
	above := situation.baseSeat(requester)
	if requester.Party == PlanPartySeat {
		seat, _ := situation.Plan.seat(above)
		above = seat.Above
	}
	if above == "" {
		return CrewMember{Party: PlanPartyOwner}
	}
	return CrewMember{Party: PlanPartySeat, Seat: above}
}

func (situation CrewSituation) refuseOutside(requester CrewMember, ground StructureGround, why string) StructureAnswer {
	switch {
	case requester.Party == PlanPartyOwner:
		return refuseGesture(StructureReasonOutside, ground, why, "Invite them into another thread.")
	case requester.Party != PlanPartyOutside:
		return refuseGesture(StructureReasonOutside, ground, why, situation.changeOrTellAbove(requester))
	}
	for _, seat := range situation.Plan.Seats {
		if situation.IsShared && situation.Plan.takesThreadsOf(seat, PlanPartyOutside) {
			answer := refuseGesture(StructureReasonOutside, ground, why,
				fmt.Sprintf("Write to %s: that seat opens threads at the request of the outside.", SeatAddress(situation.CrewID, seat.Key)))
			answer.OpenSeat = seat.Key
			return answer
		}
	}
	return refuseGesture(StructureReasonOutside, ground, why, "Nothing here is open to the outside. Ask the person this thread belongs to.")
}

func (situation CrewSituation) refusePaused(requester CrewMember) StructureAnswer {
	if requester.Party == PlanPartyOutside {
		return refuseGesture(StructureReasonCrewPaused, StructureGround{}, "Nothing new can start here now.", outsideWaits)
	}
	why := "The crew is paused. Nothing new starts."
	if seats := situation.pausingSeats(); len(seats) > 0 {
		why = fmt.Sprintf("The crew is paused until an agent at the right level holds %s. Nothing new starts.", quotedSeats(seats))
	}
	return refuseGesture(StructureReasonCrewPaused, StructureGround{},
		why,
		fmt.Sprintf("Finish, reply, close or hand off what is in progress. If this cannot wait, tell %s.",
			situation.tellAbove(requester).describe()))
}

func quotedSeats(seats []SeatKey) string {
	names := make([]string, 0, len(seats))
	for _, seat := range seats {
		names = append(names, fmt.Sprintf("seat %q", seat))
	}
	return strings.Join(names, " or ")
}
