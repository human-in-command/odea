package domain

import (
	"fmt"
	"slices"
)

func judgeOpenThread(situation CrewSituation, gesture StructureGesture) StructureAnswer {
	requester := gesture.By.Party
	isAsked := situation.baseSeat(gesture.By) == ""
	opener, template := situation.openingOf(gesture)
	seat, known := situation.Plan.seat(opener)
	opensForRequester := isAsked && seat.OpensThreads.opensFor(requester) && !seat.OpensThreads.isNever()
	unforeseen := slices.DeleteFunc(slices.Clone(gesture.Named), func(named CrewMember) bool {
		return named.isSame(gesture.By) || (named.Party == PlanPartySeat && named.Seat == opener) ||
			findPlanThread(situation.Plan.Templates, template).lists(named)
	})
	isOutside := func(named CrewMember) bool { return named.Party == PlanPartyOutside }
	switch {
	case requester == PlanPartyOutside && !opensForRequester:
		return situation.refuseOutside(gesture.By, onSeat(SeatConstraintOpensThreads), "No thread is opened there at the request of the outside.")
	case isAsked && !known && !slices.ContainsFunc(gesture.Named, isSeatMember):
		return allowGesture(StructureReasonNotConcerned)
	case slices.ContainsFunc(unforeseen, isOutside):
		return situation.refuseOutside(gesture.By, onThread(PlanThreadConstraintParticipants), "No one from outside is expected in this thread.")
	case situation.reachesTop(gesture):
		return allowGesture(StructureReasonNeverRefused)
	}
	end := findPlanThread(situation.Plan.Templates, template).End
	if end.Kind == PlanThreadEndsAfterAnswer && len(end.awaitedBy(opener)) == 0 {
		return situation.refuseFixed(gesture.By, onThread(PlanThreadConstraintEnd),
			fmt.Sprintf("Seat %q cannot open template %q, which waits for the answer of no one else.", opener, template))
	}
	if refusal, reached := situation.threadLimit(gesture.By, seat, template); reached {
		return refusal
	}
	isListed := seat.OpensThreads.lists(template) && (gesture.By.Party == PlanPartySeat || opensForRequester)
	if isListed && len(unforeseen) == 0 {
		return allowGesture(StructureReasonForeseen)
	}
	if requester == PlanPartyOutside {
		return situation.refuseOutside(gesture.By, onThread(PlanThreadConstraintParticipants), "These participants are not expected in this thread.")
	}
	scope := agreementScope{strictlyAbove: []SeatKey{opener}}
	for _, named := range unforeseen {
		scope.strictlyAbove = append(scope.strictlyAbove, situation.baseSeat(named))
		scope.owner = scope.owner || named.Party == PlanPartyOwner
	}
	ground := onSeat(SeatConstraintOpensThreads)
	if isListed {
		ground = onThread(PlanThreadConstraintParticipants)
	}
	return situation.needAgreement(gesture.By, ground, scope, "The plan does not foresee this thread, or someone in it.")
}

func (situation CrewSituation) openingOf(gesture StructureGesture) (SeatKey, PlanThreadKey) {
	if base := situation.baseSeat(gesture.By); base != "" {
		return base, gesture.Template
	}
	seat, _ := situation.Plan.seat(gesture.Target.Seat)
	if seat.OpensThreads.opensFor(gesture.By.Party) {
		return gesture.Target.Seat, situation.Plan.templateFor(seat, gesture.By.Party)
	}
	return gesture.Target.Seat, gesture.Template
}

func isSeatMember(member CrewMember) bool { return member.Party == PlanPartySeat }

func (plan StructurePlan) templateFor(seat Seat, party PlanParty) PlanThreadKey {
	if seat.OpensThreads == nil {
		return ""
	}
	for _, entry := range seat.OpensThreads.Templates {
		if findPlanThread(plan.Templates, entry.Template).hasParty(party) {
			return entry.Template
		}
	}
	return ""
}

func (situation CrewSituation) threadLimit(requester CrewMember, seat Seat, template PlanThreadKey) (StructureAnswer, bool) {
	opening := seat.OpensThreads
	if opening == nil {
		return StructureAnswer{}, false
	}
	if opening.isNever() {
		return situation.refuseLimit(requester, onSeat(SeatConstraintOpensThreads), fmt.Sprintf("Seat %q never opens a thread.", seat.Key)), true
	}
	opened := situation.openedBy(seat.Key, "")
	if opening.Total != nil && !opening.Total.Unlimited && opened >= opening.Total.AtMost {
		return situation.refuseLimit(requester, onSeat(SeatConstraintOpensThreads),
			fmt.Sprintf("Seat %q has %d threads open, for %d at most.", seat.Key, opened, opening.Total.AtMost)), true
	}
	for _, entry := range opening.Templates {
		if entry.Template != template || entry.AtMost == nil {
			continue
		}
		if fromTemplate := situation.openedBy(seat.Key, template); fromTemplate >= *entry.AtMost {
			return situation.refuseLimit(requester, onSeat(SeatConstraintOpensThreads), fmt.Sprintf("Seat %q has %d threads open from template %q, for %d at most.",
				seat.Key, fromTemplate, template, *entry.AtMost)), true
		}
	}
	return StructureAnswer{}, false
}

func judgeReopenThread(situation CrewSituation, gesture StructureGesture) StructureAnswer {
	thread := gesture.Thread
	switch {
	case gesture.By.Party == PlanPartyOutside:
		return situation.refuseOutside(gesture.By, onThread(PlanThreadConstraintEnd), "Someone from outside cannot reopen a thread.")
	case thread.isStanding() && situation.Plan.threadOf(thread).Key != "":
		return situation.refuseFixed(gesture.By, onThread(PlanThreadConstraintEnd),
			"This thread is written in the plan, and the owner closed it: only the owner reopens it.")
	case thread.isStanding():
		return situation.refuseFixed(gesture.By, onThread(PlanThreadConstraintEnd), "This thread was closed when the plan removed it.")
	}
	seat, _ := situation.Plan.seat(thread.OpenedBy)
	if refusal, reached := situation.threadLimit(gesture.By, seat, thread.Key); reached {
		return refusal
	}
	if isSeatMember(gesture.By) && gesture.By.Seat == thread.OpenedBy && seat.OpensThreads.lists(thread.Key) {
		return allowGesture(StructureReasonForeseen)
	}
	return situation.needAgreement(gesture.By, onSeat(SeatConstraintOpensThreads),
		agreementScope{strictlyAbove: []SeatKey{thread.OpenedBy}, owner: thread.OpenedBy == ""},
		"The plan does not foresee that this seat reopens this thread.")
}
