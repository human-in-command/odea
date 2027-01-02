package domain

import (
	"fmt"
	"slices"
	"time"

	"odea/shared/apiv3"
)

type SeatWait struct {
	Seat           SeatKey
	AskedAt        time.Time
	AnnouncedUntil time.Time
	RemindedAt     time.Time
	ResumedAt      time.Time
	IsOnHold       bool
	HasAnnounced   bool
	IsAtRequester  bool
	LeftSeats      []SeatKey
}

func (wait SeatWait) dueAt(within time.Duration) time.Time {
	if !wait.AnnouncedUntil.IsZero() {
		return wait.AnnouncedUntil
	}
	return wait.AskedAt.Add(within)
}

func (wait SeatWait) movesUpAt(within time.Duration) time.Time {
	from := slices.MaxFunc([]time.Time{wait.RemindedAt, wait.ResumedAt, wait.AnnouncedUntil}, time.Time.Compare)
	return from.Add(within)
}

func (wait SeatWait) PassedTo(receiver RequestReceiver, moment time.Time) SeatWait {
	if receiver.Seat != wait.Seat && slices.Contains(wait.LeftSeats, receiver.Seat) {
		return wait
	}
	passed := SeatWait{Seat: receiver.Seat, AskedAt: moment, LeftSeats: slices.Clone(wait.LeftSeats), HasAnnounced: wait.HasAnnounced}
	passed.LeftSeats = slices.DeleteFunc(passed.LeftSeats, func(left SeatKey) bool { return left == receiver.Seat })
	if receiver.Seat != wait.Seat {
		passed.LeftSeats = append(passed.LeftSeats, wait.Seat)
	}
	if receiver.IsRequester {
		passed.RemindedAt = moment
		passed.IsAtRequester = receiver.Party == PlanPartySeat
	}
	return passed
}

func (wait SeatWait) CheckAnnouncement(messageID int64) *Refusal {
	if !wait.HasAnnounced {
		return nil
	}
	return Conflict(apiv3.CodeAlreadyDone, "A duration was already announced for this request: it is announced once.",
		fmt.Sprintf("Say that you work on it without a duration: odea status %d in_progress. Answer it before the structure passes it to the seat above.", messageID))
}
