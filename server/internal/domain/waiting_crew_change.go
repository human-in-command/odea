package domain

import (
	"fmt"
	"strings"
	"time"

	"odea/shared/apiv3"
)

type WaitingCrewChange struct {
	ChangeID    int64
	CrewID      int64
	OwnerUserID int64
	StructureID int64
	Version     int
	Gesture     CrewChangeGesture
	DecidedBy   *int64
	Since       time.Time
	Asked       []SeatReadiness
	Seats       []AwaitedSeat
}

func NoWaitingChange() *Refusal {
	return Conflict(apiv3.CodeAlreadyDone, "No change waits in this crew.", "Read the crew again: the change already applies, or another one replaced it.")
}

func CheckCancelWaitingRemoval(waiting *WaitingCrewChange) *Refusal {
	if waiting == nil {
		return Conflict(apiv3.CodeStructureRefuses,
			"No removal is waiting in this crew.",
			"Read the crew again: the removal already completed, was cancelled, or was never scheduled.")
	}
	if waiting.Gesture != CrewChangeRemove {
		return Conflict(apiv3.CodeStructureRefuses,
			"The change waiting in this crew is not a removal.",
			"Only a waiting crew removal can be cancelled here.")
	}
	return nil
}

func (waiting WaitingCrewChange) line(followed int64) string {
	var change string
	switch {
	case waiting.Gesture == CrewChangeRemove:
		change = "its removal"
	case waiting.StructureID != followed:
		change = fmt.Sprintf("its move to the structure #%d", waiting.StructureID)
	default:
		change = fmt.Sprintf("version %d", waiting.Version)
	}
	seats := make([]string, 0, len(waiting.Seats))
	for _, seat := range waiting.Seats {
		seats = append(seats, fmt.Sprintf("%s %d of %d", seat.Seat, seat.Ready, seat.Expected))
	}
	return fmt.Sprintf("Waiting since %s: %s, until the seats are ready (%s).", waiting.Since.UTC().Format(time.RFC3339), change, strings.Join(seats, ", "))
}
