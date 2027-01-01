package apiv3

import "time"

type StructureLink struct {
	CrewID      int64     `json:"crew_id"`
	StructureID int64     `json:"structure_id"`
	Key         string    `json:"key"`
	Version     int       `json:"version"`
	LinkedAt    time.Time `json:"linked_at"`
}
