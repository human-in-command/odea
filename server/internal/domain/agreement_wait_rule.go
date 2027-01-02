package domain

import (
	"slices"
	"time"
)

func NewAgreementWait(agreement CrewAgreement, now time.Time, told ...int64) AgreementWait {
	return AgreementWait{SeatWait: SeatWait{Seat: agreement.Approver.Seat, AskedAt: now}, Agreement: agreement, Told: told}
}

func (wait AgreementWait) HasLeft(approver CrewMember) bool {
	return approver.Party == PlanPartySeat && slices.Contains(wait.LeftSeats, approver.Seat)
}

func (wait AgreementWait) atItsApprover(now time.Time) AgreementWait {
	approver := wait.Agreement.Approver
	if approver.Party != PlanPartySeat || approver.Seat == wait.Seat {
		return wait
	}
	if wait.Seat == "" {
		wait.Seat = approver.Seat
		return wait
	}
	return AgreementWait{SeatWait: wait.PassedTo(RequestReceiver{CrewMember: approver}, now), Agreement: wait.Agreement}
}

func (wait AgreementWait) PausedBy(pauses map[int64]OwnerPause) AgreementWait {
	wait.SeatWait = wait.pausedBy(wait.Told, pauses)
	return wait
}

func (wait SeatWait) pausedBy(told []int64, pauses map[int64]OwnerPause) SeatWait {
	known, waiting := 0, 0
	for _, lineage := range told {
		pause, isKnown := pauses[lineage]
		if !isKnown {
			continue
		}
		known++
		if pause.IsWaiting {
			waiting++
		}
		if pause.ResumedAt.After(wait.ResumedAt) {
			wait.ResumedAt = pause.ResumedAt
		}
	}
	wait.IsOnHold = known > 0 && waiting == known
	return wait
}
