package domain

import "time"

// ThreadStateChange is a close or a reopen asked in the interface.
type ThreadStateChange struct {
	Thread          Thread
	At              time.Time
	SystemMessageID int64
}
