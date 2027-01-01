package domain

import (
	"slices"
	"time"
)

func (opener SeatedOpener) OpenAtSeat(party PlanParty, goal string, now time.Time) (TemplateOpening, error) {
	plan := opener.Version.Plan
	seat, known := plan.seat(opener.Seat)
	if !known || (party != PlanPartyOwner && !plan.takesThreadsOf(seat, party)) {
		return TemplateOpening{}, opener.refuseClosedSeat(party)
	}
	receiver, held := opener.receiverFor(party)
	if !held {
		return TemplateOpening{}, refuseUnheldSeat(party)
	}
	opening := TemplateOpening{Goal: goal}
	if template := plan.templateFor(seat, party); template != "" {
		var err error
		opener.SessionID = receiver.SessionID
		if opening, err = opener.OpenFrom(template, goal, []int64{receiver.SessionID}, now); err != nil {
			return TemplateOpening{}, refuseSeatGoal(goal)
		}
	}
	opening.Addressed = AddressedSeat{CrewID: opener.Crew.ID, Key: opener.Seat}
	opening.CrewOwner, opening.IsForOutside = opener.OwnerUserID, party == PlanPartyOutside
	opening.Entering = slices.Insert(opening.Entering, 0, receiver)
	if opening.IsForOutside {
		opening.EmptySeats = nil
	}
	return opening, nil
}

func (plan StructurePlan) takesThreadsOf(seat Seat, party PlanParty) bool {
	if party == PlanPartyOwnerAgents && seat.Above == "" {
		return true
	}
	isOpen := seat.OpensThreads.opensFor(party) && !seat.OpensThreads.isNever()
	return isOpen && (party != PlanPartyOutside || plan.templateFor(seat, party) != "")
}
