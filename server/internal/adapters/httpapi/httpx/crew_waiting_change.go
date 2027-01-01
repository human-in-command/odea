package httpx

import (
	"time"

	"odea/server/internal/domain"
)

type CrewWaitingChangeJSON struct {
	ChangeID    int64                 `json:"change_id"`
	Gesture     domain.WaitingGesture `json:"gesture"`
	StructureID int64                 `json:"structure_id"`
	Version     int                   `json:"version"`
	Since       time.Time             `json:"since"`
	Seats       []CrewAwaitedSeatJSON `json:"seats"`
}

func CrewWaitingChangeOf(waiting *domain.WaitingCrewChange) *CrewWaitingChangeJSON {
	if waiting == nil {
		return nil
	}
	shown := CrewWaitingChangeJSON{
		ChangeID: waiting.ChangeID, Gesture: domain.WaitingGesture(waiting.Gesture), StructureID: waiting.StructureID, Version: waiting.Version,
		Since: waiting.Since.UTC(), Seats: make([]CrewAwaitedSeatJSON, 0, len(waiting.Seats)),
	}
	for _, seat := range waiting.Seats {
		shown.Seats = append(shown.Seats, CrewAwaitedSeatJSON{
			Seat: seat.Seat, Name: seat.Name, Sessions: seat.Sessions, Ready: seat.Ready, Expected: seat.Expected,
		})
	}
	return &shown
}
