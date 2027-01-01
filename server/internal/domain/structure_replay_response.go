package domain

import "time"

type StructureReplayResponse struct {
	Asking   CrewMember
	Asked    CrewMember
	Requests int
	Answered int
	Median   time.Duration
	Slow     time.Duration
}
