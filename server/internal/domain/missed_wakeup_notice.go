package domain

import "time"

type MissedWakeupNotice struct {
	ThreadID  int64
	WakeupID  int64
	Number    int
	MessageID int64
	DueAt     time.Time
}
