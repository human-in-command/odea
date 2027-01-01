package httpx

import "odea/server/internal/domain"

type StructureCrewSetupJSON struct {
	Name         string          `json:"name"`
	RepositoryID *int64          `json:"repository_id,omitempty"`
	Mode         domain.CrewMode `json:"mode"`
}

func StructureCrewSetupOf(setup *domain.StructureChangeSetup) *StructureCrewSetupJSON {
	if setup == nil {
		return nil
	}
	return &StructureCrewSetupJSON{Name: setup.Name, RepositoryID: setup.RepositoryID, Mode: setup.Mode}
}
