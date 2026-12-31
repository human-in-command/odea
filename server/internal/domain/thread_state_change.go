package domain

import "time"

type ThreadStateChange struct {
	Thread          Thread
	At              time.Time
	SystemMessageID int64
}
