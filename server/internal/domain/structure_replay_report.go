package domain

import "time"

type StructureReplayReport struct {
	Since        time.Time
	Until        time.Time
	Answers      []StructureReplayAnswer
	NotJudged    []StructureReplayGap
	Unclassified []StructureReplayThread
	Liaison      []StructureReplayThread
	WithoutSeat  []StructureReplaySession
	Responses    []StructureReplayResponse
}
