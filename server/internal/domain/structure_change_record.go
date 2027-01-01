package domain

import "time"

type StructureChangeRecord struct {
	ID              int64
	StructureID     int64
	Version         int
	BaseVersion     int
	Gesture         CrewChangeGesture
	State           StructureChangeState
	AuthorSessionID *int64
	AuthorIsGone    bool
	Author          *StructureAuthor
	Reason          string
	Setup           *StructureChangeSetup
	Answer          *StructureChangeAnswer
	CreatedAt       time.Time
	Crews           []StructureChangeCrew
	HiddenCrews     int
}
