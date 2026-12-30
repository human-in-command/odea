package domain

import "time"

type ThreadStep struct {
	ID        int64
	ThreadID  int64
	Body      string
	Status    ThreadStepStatus
	AddedAt   time.Time
	AddedBy   int64
	StatusAt  *time.Time
	UpdatedAt time.Time
}
