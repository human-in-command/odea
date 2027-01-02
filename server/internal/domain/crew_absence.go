package domain

import "time"

type CrewAbsence struct {
	Seat        SeatKey
	AbsentSince time.Time
	PauseLifted bool
	LiftedAt    *time.Time
	AlertedAt   *time.Time
}
