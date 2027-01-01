package domain

import "odea/shared/apiv3"

type ThreadCrew struct {
	StructureID   int64
	StructureName string
	CrewID        int64
	CrewName      string
	Plan          StructurePlan
	HeldSeats     map[int64]SeatKey
}

func (crew *ThreadCrew) Shown() *apiv3.ThreadStructure {
	if crew == nil {
		return nil
	}
	return &apiv3.ThreadStructure{
		StructureID: crew.StructureID, StructureName: crew.StructureName, CrewID: crew.CrewID, CrewName: crew.CrewName,
	}
}

func (crew *ThreadCrew) SeatShownFor(sessionID *int64) *apiv3.ThreadStructureSeat {
	if crew == nil || sessionID == nil {
		return nil
	}
	key, isHeld := crew.HeldSeats[*sessionID]
	if !isHeld {
		return nil
	}
	seat, isPlanned := crew.Plan.SeatOf(key)
	if !isPlanned {
		return nil
	}
	return &apiv3.ThreadStructureSeat{Key: string(seat.Key), Name: seat.Name}
}
