package domain

import (
	"slices"
	"time"
)

type ThreadItem struct {
	DocumentIDs []int64
	JoinedAt    time.Time
	MessageID   int64
}

func (item ThreadItem) IsPinnedBy(pins []CrewPinReading) bool {
	return slices.ContainsFunc(pins, func(pin CrewPinReading) bool { return slices.Contains(item.DocumentIDs, pin.DocumentID) })
}
