package domain

import "time"

type CrewThreadOrigin struct {
	ThreadID    int64
	CrewID      int64
	StructureID int64
	Version     int
	Kind        StructureObject
	Key         PlanThreadKey
	OpenedBy    SeatKey
	End         PlanThreadEnd
	IsKept      bool
	LinkedAt    *time.Time
}

func (origin CrewThreadOrigin) Origin() StructureOrigin {
	return StructureOrigin{
		CrewID: origin.CrewID, StructureID: origin.StructureID, Version: origin.Version, Kind: origin.Kind, Key: string(origin.Key),
	}
}
