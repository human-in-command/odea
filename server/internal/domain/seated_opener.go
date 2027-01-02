package domain

type SeatedOpener struct {
	Crew        Crew
	OwnerUserID int64
	Seat        SeatKey
	SessionID   int64
	IsInside    bool
	Version     StructureVersion
	Seated      map[SeatKey][]SeatedSession
	Documents   map[PlanDocumentKey]int64
}
