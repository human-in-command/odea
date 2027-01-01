package structures

import "odea/server/internal/domain"

type CrewSetup struct {
	StructureID  int64
	Version      int
	RepositoryID *int64
	Name         string
	Mode         domain.CrewMode
	Documents    map[domain.PlanDocumentKey]int64
	Reason       string
}
