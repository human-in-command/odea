package domain

import "odea/shared/apiv3"

type SeenCrew struct {
	Audience  CrewAudience
	Crew      ThreadCrew
	ThreadIDs []int64
}

type SeenCrews struct {
	ByThread      map[int64]*apiv3.ThreadCrew
	SeatBySession map[int64]*apiv3.ThreadStructureSeat
}

func ShowCrews(actor Actor, crews []SeenCrew) SeenCrews {
	seen := SeenCrews{ByThread: map[int64]*apiv3.ThreadCrew{}, SeatBySession: map[int64]*apiv3.ThreadStructureSeat{}}
	for index := range crews {
		if !crews[index].Audience.Includes(actor) {
			continue
		}
		crew := &crews[index].Crew
		for _, threadID := range crews[index].ThreadIDs {
			seen.ByThread[threadID] = crew.Shown()
		}
		for sessionID := range crew.HeldSeats {
			if seat := crew.SeatShownFor(&sessionID); seat != nil {
				seen.SeatBySession[sessionID] = seat
			}
		}
	}
	return seen
}
