package domain

import "cmp"

type LaunchedSeat struct {
	SeatHold
	LevelUnknown bool
}

func (launched LaunchedSeat) Counted() SeatKey { return cmp.Or(launched.Seat, launched.CountsFor) }
