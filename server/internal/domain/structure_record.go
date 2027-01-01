package domain

import "time"

type StructureRecord struct {
	ID            int64
	OwnerUserID   int64
	Name          string
	Purpose       string
	Layout        StructureLayout
	LastVersion   int
	LastValidated int
	LastOpen      int
	IsHeldBack    bool
	CreatedAt     time.Time
	ArchivedAt    *time.Time
}

func (record StructureRecord) State() StructureVersionState {
	if record.LastVersion == record.LastValidated {
		return StructureVersionValidated
	}
	return StructureVersionDraft
}

func (record StructureRecord) FollowedVersion() int {
	if record.LastValidated > 0 {
		return record.LastValidated
	}
	return record.LastOpen
}
