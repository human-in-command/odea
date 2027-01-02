package domain

import (
	"encoding/json"
	"fmt"
	"strings"
)

func DecodeThreadEvent(kind string, raw json.RawMessage, content, causedBy string) (ThreadEvent, error) {
	canonical, ok := CanonicalEventKind(kind)
	if !ok {
		return nil, ErrUnknownEventKind
	}
	content = strings.TrimSpace(content)
	causedBy = strings.TrimSpace(causedBy)

	switch canonical {
	case EventKindOpened:
		return decodeOpenedEvent(raw, content, causedBy)
	case EventKindAccessChanged:
		return decodeAccessChangedEvent(raw, causedBy)
	case EventKindGoal:
		return decodeGoalEvent(raw, content, causedBy)
	case EventKindClosed:
		return decodeClosedEvent(raw, content, causedBy)
	case EventKindClosedCold:
		return decodeClosedColdEvent(raw, content)
	case EventKindClosedNoAgent:
		return decodeClosedNoAgentEvent(raw)
	case EventKindReopened:
		return decodeReopenedEvent(raw, content, causedBy)
	case EventKindRenamed:
		return decodeRenamedEvent(raw, content, causedBy)
	case EventKindMandate:
		return decodeMandateEvent(raw, content, causedBy)
	case EventKindStepAdded:
		return decodeStepAddedEvent(raw, causedBy)
	case EventKindStepStatus:
		return decodeStepStatusEvent(raw, causedBy)
	case EventKindStepRemoved:
		return decodeStepRemovedEvent(raw, causedBy)
	default:
		return decodeNonThreadEvent(canonical, raw, content, causedBy)
	}
}

func decodeNonThreadEvent(canonical EventKind, raw json.RawMessage, content, causedBy string) (ThreadEvent, error) {
	switch canonical {
	case EventKindInvited:
		return decodeInvitedEvent(raw, content, causedBy)
	case EventKindJoined:
		return decodeJoinedEvent(raw, content, causedBy)
	case EventKindRemoved:
		return decodeRemovedEvent(raw, content, causedBy)
	case EventKindLeft:
		return decodeLeftEvent(raw, content, causedBy)
	case EventKindInvitePending:
		return decodeInvitePendingEvent(raw)
	case EventKindInviteApproved:
		return decodeInviteApprovedEvent(raw)
	case EventKindInviteRefused:
		return decodeInviteRefusedEvent(raw)
	case EventKindGatewayProposal:
		return decodeGatewayProposalEvent(raw)
	case EventKindGatewayProposalDecided:
		return decodeGatewayProposalDecidedEvent(raw)
	case EventKindLaunch:
		return decodeLaunchEvent(raw, content, causedBy)
	case EventKindLaunchDone:
		return decodeLaunchDoneEvent(raw, content)
	case EventKindLaunchFailed:
		return decodeLaunchFailedEvent(raw, content)
	case EventKindEndRequested:
		return decodeEndRequestedEvent(raw, content, causedBy)
	case EventKindEndDone:
		return decodeEndDoneEvent(raw, content)
	case EventKindEndFailed:
		return decodeEndFailedEvent(raw, content)
	case EventKindEndWarned:
		return decodeEndWarnedEvent(raw)
	case EventKindRequestWithdrawn:
		return decodeRequestWithdrawnEvent(raw, content, causedBy)
	case EventKindQuestionClosed:
		return decodeQuestionClosedEvent(raw, content, causedBy)
	case EventKindQuestionReminder:
		return decodeQuestionReminderEvent(raw)
	case EventKindQuestionExpired:
		var expired QuestionExpiredEvent
		return decodeAnswerEvent(raw, &expired)
	case EventKindAnswerAutomatic:
		var ev AnswerAutomaticEvent
		return decodeAnswerEvent(raw, &ev)
	case EventKindAnswerCorrected:
		var ev AnswerCorrectedEvent
		return decodeAnswerEvent(raw, &ev)
	case EventKindAnswerMissing:
		var missing AnswerMissingEvent
		return decodeAnswerEvent(raw, &missing)
	case EventKindRequestUnanswered:
		var unanswered RequestUnansweredEvent
		return decodeAnswerEvent(raw, &unanswered)
	case EventKindCrewPaused:
		var paused CrewPausedEvent
		return decodeAnswerEvent(raw, &paused)
	case EventKindWake:
		return decodeWakeEvent(raw, content, causedBy)
	case EventKindWaitingTurn:
		return decodeWaitingTurnEvent(raw)
	case EventKindSecretForHuman:
		return decodeSecretForHumanEvent(raw, causedBy)
	case EventKindDocument:
		return decodeDocumentEvent(raw, content, causedBy)
	case EventKindBlockStatus:
		return decodeBlockStatusEvent(raw, content, causedBy)
	case EventKindBlockRemark:
		return decodeBlockRemarkEvent(raw, content, causedBy)
	case EventKindDocumentRemark:
		return decodeDocumentRemarkEvent(raw, content, causedBy)
	default:
		return nil, ErrUnknownEventKind
	}
}

func EncodeThreadEvent(ev ThreadEvent) (EventKind, []byte, error) {
	if ev == nil || !ev.Kind().Valid() {
		return "", nil, ErrUnknownEventKind
	}
	if err := ev.Required(); err != nil {
		return "", nil, err
	}
	raw, err := json.Marshal(ev)
	if err != nil {
		return "", nil, fmt.Errorf("marshal %s event: %w", ev.Kind(), err)
	}
	return ev.Kind(), raw, nil
}
