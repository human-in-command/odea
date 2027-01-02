package domain

import "time"

type StructureObservation struct {
	CrewID        int64
	StructureID   int64
	Version       int
	Gesture       StructureGestureKind
	Verdict       StructureVerdict
	Reason        StructureAnswerReason
	Ground        StructureGround
	AuthorParty   PlanParty
	AuthorSeat    SeatKey
	AuthorLineage int64
	ThreadID      int64
	IsFromMove    bool
	At            time.Time
}
