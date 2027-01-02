package domain

import "time"

type OwnerPause struct {
	IsWaiting bool
	ResumedAt time.Time
}
