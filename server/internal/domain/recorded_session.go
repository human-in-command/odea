package domain

import "time"

type RecordedSession struct {
	ID         int64
	Lineage    int64
	Agent      int64
	LaunchedBy int64
	Code       string
	StartedAt  time.Time
	EndedAt    *time.Time
	IsAsleep   bool
	Level      CognitiveLevel
}
