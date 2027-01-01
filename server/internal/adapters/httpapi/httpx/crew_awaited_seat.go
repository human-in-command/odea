package httpx

import "odea/server/internal/domain"

type CrewAwaitedSeatJSON struct {
	Seat     domain.SeatKey                `json:"seat"`
	Name     string                        `json:"name"`
	Sessions domain.StructureReadySessions `json:"sessions"`
	Ready    int                           `json:"ready"`
	Expected int                           `json:"expected"`
}
