package domain

import "odea/shared/apiv3"

// MinOtherParticipantsOpenedWithoutCreator is the least number of participants a
// thread opened without its creator takes: the creator is not in it, so two
// others must be, or it is a request to one agent rather than a thread.
const MinOtherParticipantsOpenedWithoutCreator = 2

// ValidateOpenWithoutMe refuses a thread opened for others without its creator
// when fewer than two other participants are named. A thread opened with its
// creator in it is not checked here: the creation keeps its own rule.
func ValidateOpenWithoutMe(withoutMe bool, otherParticipants int) *Refusal {
	if !withoutMe || otherParticipants >= MinOtherParticipantsOpenedWithoutCreator {
		return nil
	}
	return InvalidInput(
		apiv3.CodeNotEnoughParticipants,
		"A thread opened without you needs two participants at least.",
		"Name two participants with --with, or open the thread with you in it.",
		apiv3.FieldProblem{Name: "participants", Problem: "needs two other participants when without_me is set"},
	)
}

// IsCreatorSession tells whether an agent and its session are the creator of a
// thread. A thread that records no creating session is the creating agent's
// whatever session acts for it; otherwise the session must be the creating one.
func IsCreatorSession(thread Thread, agentID int64, sessionID *int64) bool {
	if agentID <= 0 || thread.CreatedBy != agentID {
		return false
	}
	if thread.CreatedSession == nil {
		return true
	}
	return sessionID != nil && *thread.CreatedSession == *sessionID
}

// CreatorMayCloseWithoutEntering tells whether the creator of a thread opened for
// others, without its creator entering it, keeps the right to close it. Only a
// participant reads a thread, so this right holds without being one. The caller
// checks that the session is not a participant and is still admitted to the thread.
func CreatorMayCloseWithoutEntering(thread Thread, agentID int64, sessionID *int64, openedWithoutCreator bool) bool {
	return openedWithoutCreator && IsCreatorSession(thread, agentID, sessionID)
}
