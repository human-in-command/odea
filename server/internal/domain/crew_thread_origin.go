package domain

type CrewThreadOrigin struct {
	ThreadID    int64
	CrewID      int64
	CrewName    string
	StructureID int64
	Version     int
	Kind        StructureObject
	Key         PlanThreadKey
	OpenedBy    SeatKey
	End         PlanThreadEnd
	IsKept      bool
	IsClosed    bool
}

func (origin CrewThreadOrigin) Origin() StructureOrigin {
	return StructureOrigin{
		CrewID: origin.CrewID, StructureID: origin.StructureID, Version: origin.Version, Kind: origin.Kind, Key: string(origin.Key),
	}
}
