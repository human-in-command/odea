package domain

import "time"

type StructureChangeRecord struct {
	ID              int64
	StructureID     int64
	Version         int
	Gesture         CrewChangeGesture
	AuthorSessionID *int64
	Author          *StructureAuthor
	Reason          string
	CreatedAt       time.Time
	Crews           []StructureChangeCrew
	HiddenCrews     int
}
