package domain

import "time"

type CrewThreadOrigin struct {
	ThreadID    int64
	CrewID      int64
	CrewName    string
	StructureID int64
	Version     int
	Kind        StructureObject
	Key         PlanThreadKey
	OpenedBy    SeatKey
	AboveOpener []SeatKey
	End         PlanThreadEnd
	IsKept      bool
	IsClosed    bool
	LinkedAt    *time.Time
}

func (origin CrewThreadOrigin) PlannedIn(plan StructurePlan) CrewThreadOrigin {
	origin.End, origin.AboveOpener = plan.EndOfThread(origin.Kind, origin.Key), plan.seatsAbove(origin.OpenedBy)
	return origin
}

func (origin *CrewThreadOrigin) PlaceOpener(plan StructurePlan) bool {
	if _, isPlanned := plan.seat(origin.OpenedBy); !isPlanned {
		return false
	}
	origin.AboveOpener = plan.seatsAbove(origin.OpenedBy)
	return true
}

func (origin CrewThreadOrigin) Origin() StructureOrigin {
	return StructureOrigin{
		CrewID: origin.CrewID, StructureID: origin.StructureID, Version: origin.Version, Kind: origin.Kind, Key: string(origin.Key),
	}
}
