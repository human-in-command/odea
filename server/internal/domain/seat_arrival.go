package domain

import "fmt"

type SeatArrival struct {
	SeatName string
	Lost     bool
}

func (arrival SeatArrival) LineToSession(actionID int64) string {
	return fmt.Sprintf("Your launch (action #%d) no longer has a place in the seat %q. You hold no seat.", actionID, arrival.SeatName)
}

func (arrival SeatArrival) LineToLauncher(actionID int64, session string) string {
	return fmt.Sprintf("Session %s, which you launched (action #%d), arrived late and no longer has a place in the seat %q: it holds no seat.",
		session, actionID, arrival.SeatName)
}

func (arrival SeatArrival) LineToResumed() string {
	return fmt.Sprintf("Your former place in the seat %q is no longer available. You hold no seat.", arrival.SeatName)
}

func (arrival SeatArrival) LineToLauncherOfResumed(session string) string {
	return fmt.Sprintf("Session %s, which you launched, is back, and its former place in the seat %q is no longer available: it holds no seat.",
		session, arrival.SeatName)
}

func LineToLiaisonLeavingSeat(seatName string) string {
	return fmt.Sprintf("You are now a liaison session, which holds no seat: you no longer hold the seat %q. Its brief and its limits no longer apply to you.", seatName)
}
