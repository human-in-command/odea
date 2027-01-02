package domain

import "odea/shared/apiv3"

func ShowCrews(actor Actor, crews []ThreadCrew) (map[int64]*apiv3.ThreadCrew, map[int64]*apiv3.ThreadStructureSeat) {
	byThread, seatBySession := map[int64]*apiv3.ThreadCrew{}, map[int64]*apiv3.ThreadStructureSeat{}
	for index := range crews {
		crew := &crews[index]
		if !crew.Audience.Includes(actor) {
			continue
		}
		for _, threadID := range crew.ThreadIDs {
			byThread[threadID] = crew.Shown()
		}
		for sessionID := range crew.HeldSeats {
			if seat := crew.SeatShownFor(&sessionID); seat != nil {
				seatBySession[sessionID] = seat
			}
		}
	}
	return byThread, seatBySession
}
