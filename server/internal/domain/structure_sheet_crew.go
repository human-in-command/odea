package domain

type StructureSheetCrew struct {
	Crew    CrewAtWork
	Plan    StructurePlan
	Holders map[SeatKey][]string
	OwnSeat SeatKey
	Under   []StructureSeatLoad
}
