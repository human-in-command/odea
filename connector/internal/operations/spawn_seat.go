package operations

import (
	"fmt"

	"odea/shared/apiv3"
)

func spawnSeatLine(asked string, seat *apiv3.LaunchSeat) string {
	switch {
	case seat != nil && seat.Held != "":
		return fmt.Sprintf("it will hold the seat %q", seat.Held)
	case seat != nil && asked != "":
		return fmt.Sprintf("it will hold no seat: %q is not a seat you can launch into at this level; it counts for the seat %q", asked, seat.LaunchedBy)
	case seat != nil:
		return fmt.Sprintf("it will hold no planned seat; it counts for the seat %q (--seat <key> names one)", seat.LaunchedBy)
	case asked != "":
		return "--seat had no effect: you hold no seat in a structure"
	}
	return ""
}
