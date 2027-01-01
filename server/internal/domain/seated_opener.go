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

func (opener SeatedOpener) seatedSessions() map[SeatKey][]int64 {
	sessions := map[SeatKey][]int64{}
	for seat, seated := range opener.Seated {
		for _, session := range seated {
			sessions[seat] = append(sessions[seat], session.SessionID)
		}
	}
	return sessions
}
