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
	Crews          []domain.CrewAtWork
	HeldSeats      []domain.CrewHeldSeats
	OpenThreads    []domain.PlanThread
	Documents      map[domain.PlanDocumentKey]int64
	DocumentTitles map[int64]string
}
