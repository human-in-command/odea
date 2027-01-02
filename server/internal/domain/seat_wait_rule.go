package domain

import (
	"cmp"
	"slices"
	"time"
)

func (seat Seat) answerDelay() time.Duration {
	return time.Duration(cmp.Or(seat.AnswerWithin, SeatAnswerWithinDefault))
}

func (plan StructurePlan) NextWaitStep(wait SeatWait, now time.Time) SeatWaitStep {
	seat, planned := plan.seat(wait.Seat)
	if !planned || wait.IsOnHold {
		return SeatWaitNothing
	}
	within := seat.answerDelay()
	switch {
	case wait.RemindedAt.IsZero() && !now.Before(wait.dueAt(within)):
		return SeatWaitRemind
	case wait.RemindedAt.IsZero(), now.Before(wait.movesUpAt(within)), slices.Contains(wait.LeftSeats, wait.Seat):
		return SeatWaitNothing
	}
	return SeatWaitMoveUp
}
