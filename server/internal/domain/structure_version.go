package domain

import "time"

type StructureVersion struct {
	StructureID     int64
	Number          int
	Name            string
	Purpose         string
	Plan            StructurePlan
	Documents       map[PlanDocumentKey]int64
	Reason          string
	AuthorSessionID *int64
	CreatedAt       time.Time
	ValidatedAt     *time.Time
}

func (version StructureVersion) State() StructureVersionState {
	if version.ValidatedAt == nil {
		return StructureVersionDraft
	}
	return StructureVersionValidated
}

func (version StructureVersion) CanBeValidated(lastValidated int) bool {
	return version.State() == StructureVersionDraft && version.Number > lastValidated
}
