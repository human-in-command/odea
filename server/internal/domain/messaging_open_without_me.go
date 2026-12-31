package domain

import "odea/shared/apiv3"

// Without the creator in it, two others must be, or it is a request to one agent, not a thread.
const MinOtherParticipantsOpenedWithoutCreator = 2

// A thread opened with its creator in it is not checked here: the creation keeps its own rule.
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

func IsCreatorSession(thread Thread, agentID int64, sessionID *int64) bool {
	if agentID <= 0 || thread.CreatedBy != agentID {
		return false
	}
	if thread.CreatedSession == nil {
		return true
	}
	return sessionID != nil && *thread.CreatedSession == *sessionID
}

// Only a participant reads a thread, so this right holds without being one.
// The caller checks that the session is not a participant and is still admitted to the thread.
func CreatorMayCloseWithoutEntering(thread Thread, agentID int64, sessionID *int64, openedWithoutCreator bool) bool {
	return openedWithoutCreator && IsCreatorSession(thread, agentID, sessionID)
}
