package domain

import (
	"fmt"
	"slices"
	"strings"
)

type FreedSeat struct {
	Seat string
	Crew string
	Left []SeatStandingThread
	Kept SeatWork
}

func (freed FreedSeat) Leaving(threads []SeatStandingThread) FreedSeat {
	answering := freed.Kept.ThreadIDs()
	freed.Left = slices.DeleteFunc(slices.Clone(threads), func(thread SeatStandingThread) bool {
		return thread.IsInvited || thread.WasThereBeforeLink || slices.Contains(answering, thread.ThreadID)
	})
	return freed
}

func (freed FreedSeat) LineToSession(human WelcomeAskHuman) string {
	_, humanName := welcomeHumanNames(human)
	line := fmt.Sprintf("%s took you out of the seat %q of the crew %q: its brief and its limits no longer apply to you. Go on with your task.", humanName, freed.Seat, freed.Crew)
	if len(freed.Left) > 0 {
		named := make([]string, 0, len(freed.Left))
		for _, thread := range freed.Left {
			named = append(named, fmt.Sprintf("#%d %q", thread.ThreadID, thread.Subject))
		}
		line += fmt.Sprintf(" You left %s (%s).", welcomeCounted(len(named), "thread"), strings.Join(named, ", "))
	}
	if len(freed.Kept.Requests) > 0 {
		line += " You stay in the threads where you still have to answer: " + freed.Kept.requestsText() + "."
	}
	return line
}
