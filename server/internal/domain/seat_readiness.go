package domain

import "time"

type SeatReadiness struct {
	HoldID  int64
	Seat    SeatKey
	AskedAt time.Time
	ReadyAt *time.Time
	SaidBy  *int64
}
