package domain

type SeatedOpener struct {
	Crew        Crew
	OwnerUserID int64
	Seat        SeatKey
	SessionID   int64
	Version     StructureVersion
	Seated      map[SeatKey][]SeatedSession
	Documents   map[PlanDocumentKey]int64
}
