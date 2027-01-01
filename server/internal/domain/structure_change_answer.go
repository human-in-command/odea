package domain

import "time"

type StructureChangeAnswer struct {
	Reason     string
	AnsweredAt time.Time
}
