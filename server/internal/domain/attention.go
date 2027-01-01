package domain

import "time"

type Attention struct {
	Kind        AttentionKind
	NextStep    AttentionNextStep
	Since       time.Time
	CrewID      int64
	Seat        SeatKey
	ThreadID    int64
	MessageID   int64
	AgreementID int64
	Count       int
	Gesture     StructureGestureKind
}
