package domain

import (
	"slices"
	"time"
)

func (work CrewWork) FollowAgreement(wait AgreementWait, now time.Time) AgreementFollowup {
	asked := wait.Agreement.Approver
	wait = wait.atItsApprover(now)
	if wait.Agreement.State != CrewAgreementPending || asked.Party != PlanPartySeat || wait.IsOnHold {
		return AgreementFollowup{Step: SeatWaitNothing, Approver: asked, Wait: wait}
	}
	able := work.Situation.ableToAgree(asked.Seat, wait.Agreement.Asker)
	told := slices.DeleteFunc(slices.Clone(able), func(lineage int64) bool { return !slices.Contains(wait.Told, lineage) })
	step := work.Situation.Plan.NextWaitStep(wait.SeatWait, now)
	if len(able) == 0 || step == SeatWaitMoveUp {
		return work.moveAgreementUp(wait, told, now)
	}
	followup := AgreementFollowup{Step: step, Approver: asked, Tell: able, Wait: wait}
	if len(told) > 0 {
		followup.Tell = told
		if step == SeatWaitNothing {
			followup.Tell = nil
		}
	}
	if step == SeatWaitRemind {
		followup.Wait.RemindedAt = now
	}
	return followup
}

func (work CrewWork) moveAgreementUp(wait AgreementWait, former []int64, now time.Time) AgreementFollowup {
	approver := work.approverAbove(wait)
	moved := AgreementWait{SeatWait: wait.PassedTo(RequestReceiver{CrewMember: approver}, now), Agreement: wait.Agreement}
	moved.Agreement.Approver = approver
	from, _ := work.Situation.Plan.SeatOf(wait.Seat)
	return AgreementFollowup{
		Step: SeatWaitMoveUp, Approver: approver, From: from, Tell: work.Situation.ableToAgree(approver.Seat, wait.Agreement.Asker), Former: former, Wait: moved,
	}
}

func (work CrewWork) approverAbove(wait AgreementWait) CrewMember {
	for _, above := range work.Situation.Plan.seatsAbove(wait.Seat) {
		if !slices.Contains(wait.LeftSeats, above) && work.Situation.canAgree(above, wait.Agreement.Asker) {
			return CrewMember{Party: PlanPartySeat, Seat: above}
		}
	}
	return CrewMember{Party: PlanPartyOwner}
}

func (followup AgreementFollowup) IsNeeded() bool {
	return followup.Step != SeatWaitNothing || len(followup.Tell) > 0
}
