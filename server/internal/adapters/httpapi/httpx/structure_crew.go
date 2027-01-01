package httpx

import "odea/server/internal/domain"

type StructureCrewJSON struct {
	ID           int64                                            `json:"id"`
	Name         string                                           `json:"name"`
	RepositoryID *int64                                           `json:"repository_id,omitempty"`
	Version      int                                              `json:"version"`
	Mode         domain.CrewMode                                  `json:"mode"`
	Holders      map[domain.SeatKey]int                           `json:"holders"`
	Documents    map[domain.PlanDocumentKey]StructureDocumentJSON `json:"documents,omitempty"`
	Waiting      *CrewWaitingChangeJSON                           `json:"waiting_change,omitempty"`
}

func StructureCrewsOf(crews []domain.CrewAtWork, titles map[int64]string) []StructureCrewJSON {
	shown := make([]StructureCrewJSON, 0, len(crews))
	for _, crew := range crews {
		shown = append(shown, StructureCrewJSON{
			ID: crew.ID, Name: crew.Name, RepositoryID: crew.RepositoryID, Version: crew.Version, Mode: crew.Mode, Holders: crew.Held,
			Documents: StructureDocumentsOf(crew.Documents, titles), Waiting: CrewWaitingChangeOf(crew.Waiting),
		})
	}
	return shown
}
