package domain

import (
	"fmt"

	"odea/shared/apiv3"
)

type OutsideThread struct {
	ID             int64
	State          string
	Scope          string
	Access         string
	TeamVisibility string
	Admitted       bool
	IsAuthorless   bool
	LetsIn         bool
}

func RefuseNotParticipant(t OutsideThread, notFound *Refusal) *Refusal {
	if t.outOfReach() {
		return notFound
	}
	return Forbidden(
		apiv3.CodeNotParticipant,
		fmt.Sprintf("You are not a participant of thread %d.", t.ID),
		notParticipantRemedy(t),
	)
}

func (t OutsideThread) outOfReach() bool {
	return !t.Admitted || (t.Scope == ThreadScopeTeam && t.TeamVisibility == "participants")
}

func RefuseNothingToLeave(threadID int64) *Refusal {
	return Forbidden(
		apiv3.CodeNotParticipant,
		fmt.Sprintf("You do not participate in thread %d.", threadID),
		"Nothing to leave.",
	)
}

func notParticipantRemedy(t OutsideThread) string {
	invitation := t.Access == ThreadAccessInvitation && !t.LetsIn
	decider := "creator"
	if t.IsAuthorless {
		decider = "owner"
	}
	switch {
	case t.State == ThreadStateArchived:
		return "The thread is archived and takes no new participant: open a new one with `odea open <subject>`."
	case t.State == ThreadStateClosed && invitation:
		return fmt.Sprintf("The thread is closed and takes no entry request: ask one of its participants to run `odea reopen %[1]d \"<why>\"`, then run `odea request-join %[1]d \"<why>\"`.", t.ID)
	case t.State == ThreadStateClosed:
		return fmt.Sprintf("The thread is closed: enter with `odea join %[1]d \"<why>\"`, then reopen it with `odea reopen %[1]d \"<why>\"`.", t.ID)
	case invitation:
		return fmt.Sprintf("Ask to enter with `odea request-join %d \"<why>\"`; its %s decides.", t.ID, decider)
	default:
		return fmt.Sprintf("Enter with `odea join %d \"<why>\"`, then retry.", t.ID)
	}
}
