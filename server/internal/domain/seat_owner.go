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
	return Conflict(apiv3.CodeAlreadyLiaison, ErrSeatForLiaison.Error()+".", "Choose another session.")
}

func LineToPlacedSession(held *WelcomeSeat, human WelcomeAskHuman) string {
	_, humanName := welcomeHumanNames(human)
	lines := renderWelcomeSeat(held, 0, humanName)
	if len(lines) == 0 {
		return ""
	}
	first := fmt.Sprintf("%s placed you in a seat. What follows is %s.", humanName, welcomeSeatRank)
	return strings.Join(append([]string{first}, lines[:len(lines)-1]...), "\n")
}
