package domain

import (
	"fmt"
	"strings"

	"odea/shared/apiv3"
)

func RefuseUnknownAgent(address string) *Refusal {
	return NotFound(apiv3.CodeUnknownAgent, fmt.Sprintf("Unknown agent %q.", address),
		"Verify the agent@machine address and ensure the agent has declared a session.")
}

func RefuseSeatAddressMix(named int, isWithoutMe, isForTemplate, isFree bool) *Refusal {
	if named == 1 && !isWithoutMe && !isForTemplate && !isFree {
		return nil
	}
	return InvalidInput(apiv3.CodeInvalidField, "The address of a seat opens a thread between you and whoever holds that seat, on invitation.",
		"Name this address alone, without a template, a free access or the option that keeps you out. Invite the others once the thread is open.",
		apiv3.FieldProblem{Name: "participants", Problem: "the address of a seat goes alone"})
}

func RefuseSeatAddressTeam() *Refusal {
	return InvalidInput(apiv3.CodeInvalidField, "A thread with a seat of your own crew is a personal thread.", "Leave out the team.",
		apiv3.FieldProblem{Name: "team_id", Problem: "cannot be combined with the address of a seat of the same account"})
}

func RefuseSeatAddressHere(address string) *Refusal {
	if _, isSeat := ParseSeatAddress(address); !isSeat {
		return nil
	}
	return InvalidInput(apiv3.CodeUnreadableAddress, "The address of a seat opens a thread of its own: it does not bring the seat into another one.",
		fmt.Sprintf("Open one with `odea open \"<subject>\" --with %s`.", strings.TrimSpace(address)))
}

func RefuseAgentWidening() *Refusal {
	return Forbidden(apiv3.CodeNotOwner, "This thread came from outside through a seat: it is kept for its participants, and no agent opens it to the team.",
		"Ask the person this thread belongs to.")
}

func (opener SeatedOpener) refuseClosedSeat(party PlanParty) *Refusal {
	var open []string
	for _, entry := range OpenSeatsFor(opener.Crew.ID, "", "", opener.Version.Plan, party) {
		open = append(open, entry.Address)
	}
	advice := "Ask the person this crew belongs to."
	if len(open) > 0 {
		advice = "Write to " + strings.Join(open, " or ") + "."
	}
	return NotFound(apiv3.CodeUnknownAgent, "No seat takes your threads at this address.", advice)
}

func (opener SeatedOpener) refuseUnknownSeat() *Refusal {
	var seats []string
	for _, seat := range opener.Version.Plan.Seats {
		seats = append(seats, SeatAddress(opener.Crew.ID, seat.Key))
	}
	return NotFound(apiv3.CodeUnknownAgent, fmt.Sprintf("This crew has no seat %q.", opener.Seat), "Write to "+strings.Join(seats, " or ")+".")
}

func refuseUnheldSeat(party PlanParty) *Refusal {
	if party == PlanPartyOutside {
		return Conflict(apiv3.CodeStructureRefuses, "Nobody can take a thread there now.", outsideWaits)
	}
	return Conflict(apiv3.CodeStructureRefuses, "Nobody else holds this seat now, nor any seat above it.",
		"Try again once a session holds one of them, or tell the owner of the crew.")
}

func refuseSeatGoal(given string) *Refusal {
	field := apiv3.FieldProblem{Name: "goal", Problem: "does not fit the threads of this seat"}
	if given == "" {
		return InvalidInput(apiv3.CodeInvalidField, "This seat leaves the goal to whoever opens the thread, and none was given.", "Give a goal in one sentence.", field)
	}
	return InvalidInput(apiv3.CodeInvalidField, "The threads of this seat already have their goal.", "Leave the goal out.", field)
}
