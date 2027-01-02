package domain

import (
	"fmt"
	"slices"

	"odea/shared/apiv3"
)

type SeatRequest struct {
	Address         string
	Party           PlanParty
	Present         []int64
	AnsweredSession int64
}

func (opener SeatedOpener) ReceiverHere(request SeatRequest) (SeatedSession, error) {
	plan := opener.Version.Plan
	seat, known := plan.seat(opener.Seat)
	switch {
	case request.Party == PlanPartyOutside && (!known || !plan.takesThreadsOf(seat, request.Party)):
		return SeatedSession{}, RefuseSeatAddressHere(request.Address)
	case !known:
		return SeatedSession{}, opener.refuseUnknownSeat()
	}
	here := presentAmong(opener.Seated[opener.Seat], request.Present)
	if len(here) == 0 {
		return SeatedSession{}, RefuseSeatAddressHere(request.Address)
	}
	receiver, found := opener.receiverAmong(here, request.AnsweredSession)
	if !found {
		return SeatedSession{}, Conflict(apiv3.CodeSelfTarget, fmt.Sprintf("Nobody else holds the seat %q in this thread.", seat.Name),
			"Address another participant, or ask a colleague of your seat to enter the thread first.")
	}
	return receiver, nil
}

func (opener SeatedOpener) SessionsToSpare(present []int64, answeredSession int64) []int64 {
	var spared []int64
	for _, sessions := range opener.Seated {
		presentSeat := presentAmong(sessions, present)
		receiver, found := opener.receiverAmong(presentSeat, answeredSession)
		if !found {
			continue
		}
		for _, session := range presentSeat {
			if session.SessionID != receiver.SessionID && session.SessionID != opener.SessionID {
				spared = append(spared, session.SessionID)
			}
		}
	}
	return spared
}

func (opener SeatedOpener) receiverAmong(sessions []SeatedSession, answeredSession int64) (SeatedSession, bool) {
	others := slices.DeleteFunc(slices.Clone(sessions), func(session SeatedSession) bool { return session.SessionID == opener.SessionID })
	if index := slices.IndexFunc(others, func(session SeatedSession) bool { return session.SessionID == answeredSession }); index >= 0 {
		return others[index], true
	}
	return leastBusy(others)
}

func presentAmong(sessions []SeatedSession, present []int64) []SeatedSession {
	return slices.DeleteFunc(slices.Clone(sessions), func(session SeatedSession) bool { return !slices.Contains(present, session.SessionID) })
}
