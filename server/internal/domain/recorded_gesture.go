package domain

import "time"

type RecordedGesture struct {
	At          time.Time
	Kind        StructureGestureKind
	Thread      int64
	By          RecordedActor
	Target      RecordedActor
	Named       []RecordedActor
	Level       CognitiveLevel
	IsAutomatic bool
}
