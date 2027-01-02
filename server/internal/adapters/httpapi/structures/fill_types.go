package structures

import "odea/server/internal/domain"

type crewFillJSON struct {
	CrewID int64              `json:"crew_id"`
	Seats  []crewFillSeatJSON `json:"seats"`
}

type crewFillSeatJSON struct {
	Seat     domain.SeatKey        `json:"seat"`
	Name     string                `json:"name"`
	Status   domain.CrewFillStatus `json:"status"`
	Reason   domain.CrewFillReason `json:"reason,omitempty"`
	ActionID int64                 `json:"action_id,omitempty"`
}

func crewFillToJSON(fill *domain.CrewFillResult) *crewFillJSON {
	if fill == nil {
		return nil
	}
	seats := make([]crewFillSeatJSON, 0, len(fill.Seats))
	for _, seat := range fill.Seats {
		seats = append(seats, crewFillSeatJSON{
			Seat:     seat.Seat,
			Name:     seat.Name,
			Status:   seat.Status,
			Reason:   seat.Reason,
			ActionID: seat.ActionID,
		})
	}
	return &crewFillJSON{
		CrewID: fill.CrewID,
		Seats:  seats,
	}
}
