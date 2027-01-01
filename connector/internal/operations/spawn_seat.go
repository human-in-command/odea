package operations

import (
	"fmt"

	"odea/shared/apiv3"
)

func spawnSeatLine(asked string, seat *apiv3.LaunchSeat) string {
	switch {
	case seat != nil && seat.Held != "":
		return fmt.Sprintf("it will hold the seat %q", seat.Held)
	case seat != nil && seat.LevelUnknown:
		return fmt.Sprintf("it will hold no seat: its level is not known, and the seat %q limits levels; it counts for the seat %q", asked, seat.CountsFor)
	case seat != nil && asked != "":
		return fmt.Sprintf("it will hold no seat: %q is not a seat you can launch into; it counts for the seat %q", asked, seat.CountsFor)
	case seat != nil:
		return fmt.Sprintf("it will hold no planned seat; it counts for the seat %q (--seat <key> names one)", seat.CountsFor)
	case asked != "":
		return "--seat had no effect: you hold no seat in a structure"
	}
	return ""
}
