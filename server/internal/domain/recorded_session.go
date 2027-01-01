package domain

import "time"

type RecordedSession struct {
	ID         int64
	Lineage    int64
	Agent      int64
	LaunchedBy int64
	Code       string
	AskedAt    time.Time
	StartedAt  time.Time
	EndedAt    *time.Time
	EndReason  SessionEndReason
	IsAsleep   bool
	HasRelay   bool
	Level      CognitiveLevel
}
