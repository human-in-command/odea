package domain

import "time"

type ThreadItemBound struct {
	Since          time.Time
	FirstMessageID int64
	IsClosed       bool
}

func (bound ThreadItemBound) IsOpen() bool {
	return !bound.IsClosed && bound.Since.IsZero()
}

func (bound ThreadItemBound) Hides(item ThreadItem) bool {
	return bound.IsClosed || !bound.IsOpen() && item.JoinedAt.Before(bound.Since) && item.MessageID < bound.FirstMessageID
}
