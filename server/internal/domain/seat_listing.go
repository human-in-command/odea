package domain

import "slices"

type OpenSeatEntry struct {
	Address  string  `json:"address"`
	Seat     SeatKey `json:"seat"`
	SeatName string  `json:"seat_name"`
	CrewName string  `json:"crew_name"`
}

func OpenSeatsFor(crewID int64, crewName string, plan StructurePlan, audience PlanParty) []OpenSeatEntry {
	var entries []OpenSeatEntry
	for _, seat := range plan.Seats {
		if !seat.OpensThreads.opensFor(audience) || seat.OpensThreads.isNever() {
			continue
		}
		entries = append(entries, OpenSeatEntry{
			Address: SeatAddress(crewID, seat.Key), Seat: seat.Key, SeatName: seat.Name, CrewName: crewName,
		})
	}
	return slices.Clip(entries)
}
