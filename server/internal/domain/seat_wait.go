package domain

import (
	"slices"
	"time"
)

type SeatWait struct {
	Seat           SeatKey
	AskedAt        time.Time
	AnnouncedUntil time.Time
	RemindedAt     time.Time
	ResumedAt      time.Time
	IsOnHold       bool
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
	if slices.Contains(wait.LeftSeats, receiver.Seat) {
		return wait
	}
	passed := SeatWait{Seat: receiver.Seat, AskedAt: moment, LeftSeats: slices.Clone(wait.LeftSeats)}
	if receiver.Seat != wait.Seat {
		passed.LeftSeats = append(passed.LeftSeats, wait.Seat)
	}
	if receiver.IsRequester {
		passed.RemindedAt = moment
	}
	return passed
}
