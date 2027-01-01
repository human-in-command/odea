package domain

type StructureReplayAnswer struct {
	Gesture  StructureGestureKind
	Verdict  StructureVerdict
	Reason   StructureAnswerReason
	Ground   StructureGround
	Count    int
	Examples []StructureReplayExample
}
