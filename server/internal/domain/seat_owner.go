package domain

import (
	"fmt"
	"strings"

	"odea/shared/apiv3"
)

func CheckSeatFilledByOwner(actor Actor) *Refusal {
	if actor.Kind == ActorOperator && actor.UserID > 0 {
		return nil
	}
	return Forbidden(apiv3.CodeAccessDenied, "Only the owner of a structure fills a seat from here.",
		"Ask the owner; a session that holds a seat launches into the seat under its own.")
}

func CheckSeatFreedByOwner(actor Actor) *Refusal {
	if actor.Kind == ActorOperator && actor.UserID > 0 {
		return nil
	}
	return Forbidden(apiv3.CodeAccessDenied, "Only the owner of a structure takes a session out of its seat.", "Ask the owner.")
}

func SeatNotHeldBySession() *Refusal {
	return NotFound(apiv3.CodeNotFound, "This session does not hold this seat.", "Read the crew again: the session may have left its seat.")
}

func SeatAlreadyStopping() *Refusal {
	return Conflict(apiv3.CodeAlreadyDone, "The seat of this session left the structure, and the session is already stopping.",
		"Nothing to do: its place is free once the session has stopped.")
}

func SeatNotOfCrew(seat SeatKey) *Refusal {
	return NotFound(apiv3.CodeNotFound, fmt.Sprintf("This crew has no seat %q.", seat), "Read the crew again and name one of its seats.")
}

func SeatAlreadyHeld(seatName, crewName string) *Refusal {
	return Conflict(apiv3.CodeAlreadyTaken,
		fmt.Sprintf("This session already holds the seat %q of the crew %q: a session holds one seat at most.", seatName, crewName),
		"Choose another session, or stop this one to free its seat.")
}

func SeatSessionNotFound() *Refusal {
	return NotFound(apiv3.CodeNotFound, "No running session of yours has this identifier.", "Choose a running session of yours.")
}

func SeatRefusedToLiaison() *Refusal {
	return Conflict(apiv3.CodeAlreadyLiaison, "A liaison session holds no seat.", "Choose another session.")
}

func LineToPlacedSession(held *WelcomeSeat, human WelcomeAskHuman) string {
	_, humanName := welcomeHumanNames(human)
	lines := renderWelcomePlace(held, humanName)
	if lines == nil {
		return ""
	}
	told := "Its limits are below."
	if seat, _ := held.Plan.SeatOf(held.Seat); strings.TrimSpace(seat.Brief) != "" {
		told = fmt.Sprintf("The brief of your seat, below, comes after what %s tells you and before the brief you were launched with.", humanName)
	}
	first := fmt.Sprintf("%s placed you in a seat. %s", humanName, told)
	return strings.Join(append([]string{first}, lines...), "\n")
}
