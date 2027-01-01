package domain

import (
	"cmp"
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
		return "wake everyone in " + where
	case StructureGestureLaunchSession:
		if threadID == 0 {
			return "launch a session in a new thread"
		}
		return "launch a session in " + where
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

func (agreement CrewAgreement) Act(isReader bool) string {
	kept, err := ReadKeptGesture(agreement.Request)
	plain := agreement.Gesture.asAct(agreement.Thread)
	if err != nil {
		return plain
	}
	if agreement.Gesture == StructureGestureRenameThread {
		return agreement.changeAct(plain, kept, isReader)
	}
	people := strings.Join(kept.Targets, ", ")
	if people == "" {
		return plain
	}
	where := "a thread"
	if agreement.Thread != 0 {
		where = fmt.Sprintf("thread %d", agreement.Thread)
	}
	sentences := map[StructureGestureKind]string{
		StructureGestureEnterThread: "bring " + people + " into " + where,
		StructureGestureLeaveThread: "remove " + people + " from " + where,
		StructureGestureWake:        "wake " + people + " in " + where,
		StructureGestureOpenThread:  "open a thread with " + people,
	}
	return cmp.Or(sentences[agreement.Gesture], plain)
}

func (agreement CrewAgreement) changeAct(plain string, kept KeptGesture, isReader bool) string {
	next := kept.NewName
	if kept.Call == KeptCallSetThreadGoal {
		plain, next = fmt.Sprintf("change the goal of thread %d", agreement.Thread), kept.NewGoal
	}
	if isReader && kept.Call == KeptCallSetThreadGoal && next == "" {
		return fmt.Sprintf("clear the goal of thread %d", agreement.Thread)
	}
	if !isReader || next == "" {
		return plain
	}
	return fmt.Sprintf("%s to %q", plain, next)
}

const otherCrewAsked = "Odea now asks the other crew that this gesture touches. Do not do it again: Odea does it once it is agreed, and tells you the answer."

func (agreement CrewAgreement) Waits() *Refusal {
	if agreement.State == CrewAgreementAccepted {
		return Conflict(apiv3.CodeStructureAgreement, fmt.Sprintf("Agreement %d is given by one crew.", agreement.ID), otherCrewAsked)
	}
	return Conflict(apiv3.CodeStructureAgreement, agreement.Why, fmt.Sprintf(
		"Agreement %d waits for the answer of %s. Do not do it again: Odea does it once it is agreed, and tells you the answer.",
		agreement.ID, agreement.Approver.describe()))
}

func (agreement CrewAgreement) AskLine(asker, reason string, isReader bool) string {
	place := "without a seat"
	if agreement.Asker.Seat != "" {
		place = fmt.Sprintf("of seat %q", agreement.Asker.Seat)
	}
	line := fmt.Sprintf("Agreement %d, for %s: %s, %s, wants to %s. Not foreseen: %s", agreement.ID, agreement.Approver.describe(),
		asker, place, agreement.Act(isReader), agreement.Why)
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
	isAnswered := agreement.AnsweredBySession != 0 || agreement.AnsweredByUser != 0
	line := fmt.Sprintf("Agreement %d, to %s: ", agreement.ID, agreement.Act(false))
	switch agreement.State {
	case CrewAgreementMade:
		line += "accepted, and done."
		if agreement.Gesture == StructureGestureOpenThread && agreement.Made.ThreadID != 0 {
			line += fmt.Sprintf(" It is thread %d.", agreement.Made.ThreadID)
		}
	case CrewAgreementRefused:
		line += "refused."
	case CrewAgreementNotMade:
		line += "not done."
		if isAnswered {
			line = strings.TrimSuffix(line, "not done.") + "accepted, but not done."
		}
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
