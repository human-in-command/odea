package domain

import "time"

const StructureReplayExamplesMax = 3

type StructureReplayExample struct {
	At     time.Time
	Thread int64
	Why    string
}
