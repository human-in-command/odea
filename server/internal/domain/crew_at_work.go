package domain

type CrewAtWork struct {
	Crew
	Held        map[SeatKey]int
	InstalledBy *int64
}
