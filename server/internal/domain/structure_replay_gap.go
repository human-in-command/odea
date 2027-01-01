package domain

type StructureReplayGap struct {
	Gesture StructureGestureKind
	Cause   StructureReplayGapCause
	Count   int
}
