package domain

import "slices"

type OpenSeatEntry struct {
	Address          string  `json:"address"`
	Seat             SeatKey `json:"seat"`
	SeatName         string  `json:"seat_name"`
	CrewName         string  `json:"crew_name"`
	StructurePurpose string  `json:"structure_purpose,omitempty"`
}

func OpenSeatsFor(crewID int64, crewName, purpose string, plan StructurePlan, audience PlanParty) []OpenSeatEntry {
	if audience != PlanPartyOwnerAgents {
		purpose = ""
	}
	var entries []OpenSeatEntry
	for _, seat := range plan.Seats {
		reachable := seat.OpensThreads.opensFor(audience) && !seat.OpensThreads.isNever()
		if audience == PlanPartyOwnerAgents && seat.Above == "" {
			reachable = true
		}
		if !reachable {
			continue
		}
		entries = append(entries, OpenSeatEntry{
			Address: SeatAddress(crewID, seat.Key), Seat: seat.Key, SeatName: seat.Name, CrewName: crewName, StructurePurpose: purpose,
		})
	}
	return slices.Clip(entries)
}
