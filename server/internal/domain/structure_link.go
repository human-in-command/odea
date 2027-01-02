package domain

import (
	"time"

	"odea/shared/apiv3"
)

type StructureLink struct {
	CrewID      int64
	StructureID int64
	Version     int
	Key         PlanThreadKey
	LinkedAt    time.Time
}

func (link *StructureLink) Shown() *apiv3.StructureLink {
	if link == nil {
		return nil
	}
	return &apiv3.StructureLink{
		CrewID: link.CrewID, StructureID: link.StructureID, Version: link.Version, Key: string(link.Key), LinkedAt: link.LinkedAt.UTC(),
	}
}
