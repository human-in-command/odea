package domain

import "time"

type RecordedRequest struct {
	Thread      int64
	AskedAt     time.Time
	By          RecordedActor
	Asked       RecordedActor
	AnsweredAt  *time.Time
	IsAutomatic bool
}
