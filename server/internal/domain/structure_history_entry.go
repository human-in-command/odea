package domain

import "time"

type StructureHistoryEntry struct {
	Number      int
	State       StructureVersionState
	Author      *StructureAuthor
	Reason      string
	CreatedAt   time.Time
	ValidatedAt *time.Time
}
