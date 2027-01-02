package domain

import (
	"cmp"
	"slices"
)

func (situation CrewSituation) readableFor(access PastRequestAccess) CrewSituation {
	if !access.IsBeforeLink {
		return situation
	}
	situation.Sessions = slices.DeleteFunc(slices.Clone(situation.Sessions), func(session CrewSession) bool {
		return !access.MaySessionRead(session)
	})
	return situation
}

func (situation CrewSituation) holderWithFewestRequests(seat SeatKey, excluded []int64, open map[int64]int) int64 {
	holders := slices.DeleteFunc(slices.Clone(situation.Sessions), func(session CrewSession) bool {
		return session.Seat != seat || session.Lineage == 0 || slices.Contains(excluded, session.Lineage)
	})
	if len(holders) == 0 {
		return 0
	}
	return slices.MinFunc(holders, func(left, right CrewSession) int {
		byAwake := 0
		if left.CanAnswer != right.CanAnswer {
			byAwake = 1
			if left.CanAnswer {
				byAwake = -1
			}
		}
		return cmp.Or(cmp.Compare(open[left.Lineage], open[right.Lineage]), byAwake, cmp.Compare(left.Lineage, right.Lineage))
	}).Lineage
}

func (situation CrewSituation) ReceiverAbove(wait SeatWait, requester CrewMember, open map[int64]int) RequestReceiver {
	for _, above := range situation.Plan.seatsAbove(wait.Seat) {
		lineage := situation.holderWithFewestRequests(above, nil, open)
		if lineage == 0 || slices.Contains(wait.LeftSeats, above) {
			continue
		}
		isRequester := requester.Party == PlanPartySeat && requester.Seat == above
		if isRequester && situation.session(requester.Lineage).Seat == above {
			lineage = requester.Lineage
		}
		return RequestReceiver{CrewMember: CrewMember{Party: PlanPartySeat, Seat: above, Lineage: lineage}, IsRequester: isRequester}
	}
	isRequester := situation.classify(requester).Party == PlanPartyOwner
	return RequestReceiver{CrewMember: CrewMember{Party: PlanPartyOwner, Account: situation.Owner}, IsRequester: isRequester}
}

func (situation CrewSituation) ReceiverWhenSessionLeaves(wait SeatWait, leaving int64, cause RequestMoveCause, requester CrewMember, open map[int64]int) RequestReceiver {
	if held := situation.session(leaving).Seat; held != "" {
		wait.Seat = held
	}
	if colleague := situation.holderWithFewestRequests(wait.Seat, []int64{leaving, requester.Lineage}, open); colleague != 0 {
		return RequestReceiver{CrewMember: CrewMember{Party: PlanPartySeat, Seat: wait.Seat, Lineage: colleague}}
	}
	receiver := situation.ReceiverAbove(wait, requester, open)
	if receiver.Party == PlanPartyOwner && cause == RequestMoveSeatFreed {
		return RequestReceiver{CrewMember: CrewMember{Party: PlanPartySeat, Seat: wait.Seat, Lineage: leaving}}
	}
	return receiver
}
