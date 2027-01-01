package domain

type CrewAtWork struct {
	Crew
	Held        map[SeatKey]int
	InstalledBy *int64
	Documents   map[PlanDocumentKey]int64
	Waiting     *WaitingCrewChange
}
