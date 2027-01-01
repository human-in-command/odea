package domain

import (
	"fmt"
	"slices"
)

type agreementScope struct {
	strictlyAbove []SeatKey
	atOrAbove     []SeatKey
	owner         bool
}

func (situation CrewSituation) needAgreement(requester CrewMember, ground StructureGround, scope agreementScope, why string) StructureAnswer {
	approver := situation.approver(requester, scope)
	return StructureAnswer{
		Verdict: StructureVerdictAgreement, Reason: StructureReasonNotForeseen, Ground: ground, Approver: approver,
		Why:      why,
		WhatToDo: fmt.Sprintf("Odea asks %s. Do not do it again: Odea does it once it is agreed, and tells you the answer.", approver.describe()),
	}
}

func (situation CrewSituation) approver(requester CrewMember, scope agreementScope) CrewMember {
	owner := CrewMember{Party: PlanPartyOwner}
	strict := withoutEmptySeats(append([]SeatKey{situation.baseSeat(requester)}, scope.strictlyAbove...))
	reached := withoutEmptySeats(scope.atOrAbove)
	concerned := slices.Concat(strict, reached)
	if scope.owner || len(concerned) == 0 {
		return owner
	}
	for _, candidate := range append([]SeatKey{concerned[0]}, situation.Plan.seatsAbove(concerned[0])...) {
		tooLow := slices.ContainsFunc(strict, func(seat SeatKey) bool {
			return !situation.Plan.isAbove(candidate, seat)
		}) || slices.ContainsFunc(reached, func(seat SeatKey) bool {
			return candidate != seat && !situation.Plan.isAbove(candidate, seat)
		})
		if !tooLow && situation.canAgree(candidate, requester) {
			return CrewMember{Party: PlanPartySeat, Seat: candidate}
		}
	}
	return owner
}

func (situation CrewSituation) canAgree(seat SeatKey, requester CrewMember) bool {
	return len(situation.ableToAgree(seat, requester)) > 0
}

func (situation CrewSituation) ableToAgree(seat SeatKey, requester CrewMember) []int64 {
	var lineages []int64
	for _, session := range situation.Sessions {
		launchedByRequester := requester.Lineage != 0 && session.LaunchedBy == requester.Lineage
		isRequester := session.Lineage == requester.Lineage || seat == situation.baseSeat(requester)
		if seat != "" && session.Seat == seat && session.CanAnswer && !launchedByRequester && !isRequester {
			lineages = append(lineages, session.Lineage)
		}
	}
	return lineages
}

func withoutEmptySeats(seats []SeatKey) []SeatKey {
	return slices.DeleteFunc(slices.Clone(seats), func(seat SeatKey) bool { return seat == "" })
}
