package domain

import (
	"slices"
	"time"
)

func (work CrewWork) FollowAgreement(wait AgreementWait, now time.Time) AgreementFollowup {
	asked := wait.Agreement.Approver
	if wait.Agreement.State != CrewAgreementPending || asked.Party != PlanPartySeat || wait.IsOnHold {
		return AgreementFollowup{Step: SeatWaitNothing, Approver: asked}
	}
	wait.Seat = asked.Seat
	able := work.Situation.ableToAgree(asked.Seat, wait.Agreement.Asker)
	step := work.Situation.Plan.NextWaitStep(wait.SeatWait, now)
	if len(able) == 0 || step == SeatWaitMoveUp {
		approver := work.approverAbove(wait)
		return AgreementFollowup{Step: SeatWaitMoveUp, Approver: approver, Tell: work.Situation.ableToAgree(approver.Seat, wait.Agreement.Asker)}
	}
	wasTold := slices.ContainsFunc(able, func(lineage int64) bool { return slices.Contains(wait.Told, lineage) })
	if step == SeatWaitNothing && wasTold {
		able = nil
	}
	return AgreementFollowup{Step: step, Approver: asked, Tell: able}
}

func (work CrewWork) approverAbove(wait AgreementWait) CrewMember {
	for _, above := range work.Situation.Plan.seatsAbove(wait.Seat) {
		if !slices.Contains(wait.LeftSeats, above) && work.Situation.canAgree(above, wait.Agreement.Asker) {
			return CrewMember{Party: PlanPartySeat, Seat: above}
		}
	}
	return CrewMember{Party: PlanPartyOwner}
}
