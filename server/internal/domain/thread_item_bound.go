package domain

import "time"

type ThreadItemBound struct {
	Since          time.Time
	FirstMessageID int64
}

func (bound ThreadItemBound) IsOpen() bool {
	return bound.Since.IsZero()
}

func (bound ThreadItemBound) Hides(item ThreadItem) bool {
	return !bound.IsOpen() && item.JoinedAt.Before(bound.Since) && item.MessageID < bound.FirstMessageID
}
