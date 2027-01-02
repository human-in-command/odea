package structures

import "odea/server/internal/domain"

type RequestCard struct {
	Request        domain.StructureChangeRecord
	StructureName  string
	Before         *VersionRef
	After          *VersionRef
	Comparison     domain.StructureComparison
	SessionsBefore domain.PlanCount
	SessionsAfter  domain.PlanCount
	ModeBefore     domain.CrewMode
	ModeAfter      domain.CrewMode
	Crews          []domain.CrewAtWork
	HeldSeats      []domain.CrewHeldSeats
	OpenThreads    []domain.PlanThread
	StayingThreads []string
	Documents      map[domain.PlanDocumentKey]int64
	DocumentTitles map[int64]string
	RemovalPreview *domain.CrewRemovalPreview
}
