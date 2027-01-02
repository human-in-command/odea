package domain

type CrewAtWork struct {
	Crew
	Held        map[SeatKey]int
	InstalledBy *int64
	Documents   map[PlanDocumentKey]int64
	Waiting     *WaitingCrewChange
	Absences    []CrewAbsence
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
