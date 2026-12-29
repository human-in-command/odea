package domain

import "time"

type HumanEdit struct {
	BlockID         int64
	Version         int
	At              time.Time
	Content         *string
	Caption         *string
	PreviousContent *string
	PreviousCaption *string
	CurrentContent  *string
	CurrentCaption  *string
}
