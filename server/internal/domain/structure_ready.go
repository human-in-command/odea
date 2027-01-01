package domain

import "slices"

func seatsToBeReady(before, after StructurePlan) []StructureReadySeat {
	awaited := map[SeatKey]StructureReadySessions{}
	for _, seat := range before.Seats {
		if _, kept := after.seat(seat.Key); !kept {
			awaited[seat.Key] = StructureReadyEverySession
		}
	}
	for _, thread := range before.Threads {
		next := findPlanThread(after.Threads, thread.Key)
		loses := slices.ContainsFunc(thread.Participants, func(participant PlanParticipant) bool {
			return !slices.ContainsFunc(next.Participants, participant.isSameParty)
		})
		if next.Key != "" && !loses {
			continue
		}
		for _, participant := range thread.Participants {
			if participant.Party == PlanPartySeat && awaited[participant.Seat] == "" {
				awaited[participant.Seat] = StructureReadyOneSession
			}
		}
	}
	var ready []StructureReadySeat
	for _, seat := range before.Seats {
		if sessions := awaited[seat.Key]; sessions != "" {
			ready = append(ready, StructureReadySeat{Seat: seat.Key, Sessions: sessions})
		}
	}
	return ready
}
