package session

import "odea/server/internal/domain"

type SessionSeatRow struct {
	CrewID        int64
	CrewName      string
	StructureID   int64
	StructureName string
	Key           string
	Name          string
	Audience      domain.CrewAudience
}
