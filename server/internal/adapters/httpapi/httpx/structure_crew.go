package httpx

import (
	"time"

	"odea/server/internal/domain"
)

type StructureCrewJSON struct {
	ID             int64                                            `json:"id"`
	Name           string                                           `json:"name"`
	RepositoryID   *int64                                           `json:"repository_id,omitempty"`
	Version        int                                              `json:"version"`
	Mode           domain.CrewMode                                  `json:"mode"`
	Holders        map[domain.SeatKey]int                           `json:"holders"`
	EmptySeats     int                                              `json:"empty_seats,omitempty"`
	Documents      map[domain.PlanDocumentKey]StructureDocumentJSON `json:"documents,omitempty"`
	Waiting        *CrewWaitingChangeJSON                           `json:"waiting_change,omitempty"`
	Paused         bool                                             `json:"paused,omitempty"`
	PausedManually bool                                             `json:"paused_manually,omitempty"`
	PausedAt       *time.Time                                       `json:"paused_at,omitempty"`
	PausedBySeat   domain.SeatKey                                   `json:"paused_by_seat,omitempty"`
	PausingSeats   []domain.SeatKey                                 `json:"pausing_seats,omitempty"`
}

func StructureCrewsOf(crews []domain.CrewAtWork, titles map[int64]string) []StructureCrewJSON {
	shown := make([]StructureCrewJSON, 0, len(crews))
	for _, crew := range crews {
		var pausedAt *time.Time
		if crew.PausedAt != nil {
			t := crew.PausedAt.UTC()
			pausedAt = &t
		}
		shown = append(shown, StructureCrewJSON{
			ID: crew.ID, Name: crew.Name, RepositoryID: crew.RepositoryID, Version: crew.Version, Mode: crew.Mode, Holders: crew.Held,
			EmptySeats: crew.EmptySeats, Documents: StructureDocumentsOf(crew.Documents, titles), Waiting: CrewWaitingChangeOf(crew.Waiting),
			Paused: crew.IsPaused(), PausedManually: crew.PausedAt != nil, PausedAt: pausedAt,
			PausedBySeat: crew.PausedBySeat, PausingSeats: crew.PausingSeats(),
		})
	}
	return shown
}
