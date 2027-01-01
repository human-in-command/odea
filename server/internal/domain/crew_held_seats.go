package domain

import (
	"fmt"
	"strings"
)

type CrewHeldSeats struct {
	CrewID   int64          `json:"crew_id"`
	CrewName string         `json:"crew_name"`
	Seats    []CrewHeldSeat `json:"seats"`
}

func (held CrewHeldSeats) describe() string {
	names := make([]string, 0, len(held.Seats))
	for _, seat := range held.Seats {
		names = append(names, fmt.Sprintf("%q", seat.Name))
	}
	return fmt.Sprintf("crew %q: %s", held.CrewName, strings.Join(names, ", "))
}
