package domain

import "fmt"

type SeatArrival struct {
	SeatName string
	Lost     bool
}

func (arrival SeatArrival) LineToSession(actionID int64) string {
	return fmt.Sprintf("Your launch (action #%d) had expired when you arrived, and its place in the seat %q is no longer free. You hold no seat.",
		actionID, arrival.SeatName)
}

func (arrival SeatArrival) LineToLauncher(actionID int64, session string) string {
	return fmt.Sprintf("Session %s, which you launched (action #%d), arrived after its launch expired. Its place in the seat %q is no longer free: it holds no seat.",
		session, actionID, arrival.SeatName)
}
