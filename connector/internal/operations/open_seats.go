package operations

import "odea/shared/apiv3"

func appendOpenSeats(text string, seats []apiv3.OpenSeatEntry) string {
	if len(seats) == 0 {
		return text
	}
	lines := []string{"Seats you can open a thread with (odea open \"<subject>\" --with <address>)"}
	for _, seat := range seats {
		line := "  " + seat.Address + " — " + OneLine(seat.SeatName, 60) + ", crew " + OneLine(seat.CrewName, 60)
		if purpose := OneLine(seat.StructurePurpose, 120); purpose != "" {
			line += ": " + purpose
		}
		lines = append(lines, line)
	}
	return text + "\n\n" + attached(lines)
}
