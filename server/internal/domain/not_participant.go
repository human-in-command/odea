package domain

import (
	"fmt"

	"odea/shared/apiv3"
)

// OutsideThread is a thread seen from a session that is not one of its
// participants.
type OutsideThread struct {
	ID             int64
	State          string
	Scope          string
	Access         string
	TeamVisibility string
	// Admitted reports whether the thread's scope admits the session.
	Admitted bool
}

// RefuseNotParticipant is the refusal of a session that must be in the thread
// and is not. notFound is what the caller answers for a missing thread; it is
// returned as is when the thread is out of the session's reach.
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

// outOfReach reports whether the thread is beyond a session that is not in it.
func (t OutsideThread) outOfReach() bool {
	return !t.Admitted || (t.Scope == ThreadScopeTeam && t.TeamVisibility == "participants")
}

// RefuseNothingToLeave is the refusal of a leave by someone who is not in the
// thread.
func RefuseNothingToLeave(threadID int64) *Refusal {
	return Forbidden(
		apiv3.CodeNotParticipant,
		fmt.Sprintf("You do not participate in thread %d.", threadID),
		"Nothing to leave.",
	)
}

// notParticipantRemedy names the commands that get a session into the thread.
func notParticipantRemedy(t OutsideThread) string {
	invitation := t.Access == ThreadAccessInvitation
	switch {
	case t.State == ThreadStateArchived:
		return "The thread is archived and takes no new participant: open a new one with `odea open <subject>`."
	case t.State == ThreadStateClosed && invitation:
		return fmt.Sprintf("The thread is closed and takes no entry request: ask one of its participants to run `odea reopen %[1]d \"<why>\"`, then run `odea request-join %[1]d \"<why>\"`.", t.ID)
	case t.State == ThreadStateClosed:
		return fmt.Sprintf("The thread is closed: enter with `odea join %[1]d \"<why>\"`, then reopen it with `odea reopen %[1]d \"<why>\"`.", t.ID)
	case invitation:
		return fmt.Sprintf("Ask to enter with `odea request-join %d \"<why>\"`; its creator decides.", t.ID)
	default:
		return fmt.Sprintf("Enter with `odea join %d \"<why>\"`, then retry.", t.ID)
	}
}
