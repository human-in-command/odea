package domain

import (
	"fmt"
	"strings"

	"odea/shared/apiv3"
)

const agreementLineMax = 1500

func (value StructureGestureKind) asAct(threadID int64) string {
	where := "a thread"
	if threadID != 0 {
		where = fmt.Sprintf("thread %d", threadID)
	}
	switch value {
	case StructureGestureOpenThread:
		return "open a thread"
	case StructureGestureEnterThread:
		return "enter " + where
	case StructureGestureLeaveThread:
		return "leave " + where
	case StructureGestureCloseThread:
		return "close " + where
	case StructureGestureRenameThread:
		return "rename " + where
	case StructureGestureReopenThread:
		return "reopen " + where
	case StructureGestureWake:
		return "wake someone in " + where
	case StructureGestureLaunchSession:
		return "launch a session"
	case StructureGestureQuestionOwner:
		return "question the owner"
	case StructureGestureChangeLevel:
		return "change a level"
	case StructureGestureReply:
		return "reply in " + where
	case StructureGestureAlertAbove:
		return "alert the seat above"
	}
	return string(value)
}

func (agreement CrewAgreement) Act() string { return agreement.Gesture.asAct(agreement.Thread) }

const otherCrewAsked = "Odea now asks the other crew that this gesture touches. Do not do it again: Odea does it once it is agreed, and tells you the answer."

func (agreement CrewAgreement) Waits() *Refusal {
	if agreement.State == CrewAgreementAccepted {
		return Conflict(apiv3.CodeStructureAgreement, fmt.Sprintf("Agreement %d is given by one crew.", agreement.ID), otherCrewAsked)
	}
	return Conflict(apiv3.CodeStructureAgreement, agreement.Why, fmt.Sprintf(
		"Agreement %d waits for the answer of %s. Do not do it again: Odea does it once it is agreed, and tells you the answer.",
		agreement.ID, agreement.Approver.describe()))
}

func (agreement CrewAgreement) AskLine(asker, reason string) string {
	line := fmt.Sprintf("Agreement %d, for %s: %s, of seat %q, wants to %s. Not foreseen: %s", agreement.ID, agreement.Approver.describe(),
		asker, agreement.Asker.Seat, agreement.Act(), agreement.Why)
	if reason = strings.TrimSpace(reason); reason != "" {
		line += " Reason given: " + reason
	}
	return TruncateRunes(line, agreementLineMax) + fmt.Sprintf("\nAnswer with `odea agreement %d yes` or `odea agreement %d no --reason \"...\"`.", agreement.ID, agreement.ID)
}

func (agreement CrewAgreement) ReasonForOthers() string {
	if agreement.State == CrewAgreementRefused {
		return "Another crew refused: " + agreement.AnswerReason
	}
	return agreement.AnswerReason
}

func (agreement CrewAgreement) AnswerLine() string {
	line := fmt.Sprintf("Agreement %d, to %s: ", agreement.ID, agreement.Act())
	switch agreement.State {
	case CrewAgreementMade:
		line += "accepted, and done."
		if agreement.Gesture == StructureGestureOpenThread && agreement.Made.ThreadID != 0 {
			line += fmt.Sprintf(" It is thread %d.", agreement.Made.ThreadID)
		}
	case CrewAgreementRefused:
		line += "refused."
	case CrewAgreementNotMade:
		line += "accepted, but not done."
	case CrewAgreementAccepted:
		line += "agreed by one crew. " + otherCrewAsked
	case CrewAgreementPending:
		line += "waiting."
	}
	if agreement.AnswerReason != "" {
		line += " " + agreement.AnswerReason
	}
	return TruncateRunes(line, agreementLineMax)
}
