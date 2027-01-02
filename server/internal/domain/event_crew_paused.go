package domain

import (
	"fmt"
	"strings"
)

type CrewPausedEvent struct {
	CrewID   int64    `json:"crew_id"`
	CrewName string   `json:"crew_name"`
	Seats    []string `json:"seats"`
}

func (CrewPausedEvent) Kind() EventKind { return EventKindCrewPaused }
func (CrewPausedEvent) threadEvent()    {}

func (paused CrewPausedEvent) Required() error {
	if paused.CrewID <= 0 || strings.TrimSpace(paused.CrewName) == "" || len(paused.Seats) == 0 {
		return ErrIncompleteEvent
	}
	for _, name := range paused.Seats {
		if strings.TrimSpace(name) == "" {
			return ErrIncompleteEvent
		}
	}
	return nil
}

func (paused CrewPausedEvent) Line() string {
	quoted := make([]string, 0, len(paused.Seats))
	for _, name := range paused.Seats {
		quoted = append(quoted, fmt.Sprintf("seat %q", name))
	}
	return fmt.Sprintf("Crew %q is paused: no agent at the required level is available for %s. Lift the pause or lower the seat minimum.", paused.CrewName, strings.Join(quoted, " and "))
}
