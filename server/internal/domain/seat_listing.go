package domain

import (
	"slices"

	"odea/shared/apiv3"
)

type OpenSeatEntry = apiv3.OpenSeatEntry

func OpenSeatsFor(crewID int64, crewName, purpose string, plan StructurePlan, audience PlanParty) []OpenSeatEntry {
	if audience != PlanPartyOwnerAgents {
		purpose = ""
	}
	var entries []OpenSeatEntry
	for _, seat := range plan.Seats {
		if !plan.takesThreadsOf(seat, audience) {
			continue
		}
		entries = append(entries, OpenSeatEntry{
			Address: SeatAddress(crewID, seat.Key), Seat: string(seat.Key), SeatName: seat.Name, CrewName: crewName, StructurePurpose: purpose,
		})
	}
	return slices.Clip(entries)
}
