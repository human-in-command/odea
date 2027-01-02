package domain

import "time"

type FigureEvent struct {
	Kind   FigureKind
	Seat   SeatKey
	Record string
	At     time.Time
	Waited time.Duration
}
