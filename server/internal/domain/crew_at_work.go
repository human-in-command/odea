package domain

type CrewAtWork struct {
	Crew
	Held        map[SeatKey]int
	EmptySeats  int
	InstalledBy *int64
	Documents   map[PlanDocumentKey]int64
	Waiting     *WaitingCrewChange
	Absences    []CrewAbsence
}

func (crew CrewAtWork) CountEmptySeats(plan StructurePlan) int {
	empty := 0
	for _, seat := range plan.Seats {
		if crew.Held[seat.Key] == 0 {
			empty++
		}
	}
	return empty
}

func (crew CrewAtWork) PausingSeats() []SeatKey {
	var seats []SeatKey
	for _, absence := range crew.Absences {
		if !absence.PauseLifted {
			seats = append(seats, absence.Seat)
		}
	}
	return seats
}

func (crew CrewAtWork) IsPaused() bool {
	return crew.PausedAt != nil || len(crew.PausingSeats()) > 0
}
