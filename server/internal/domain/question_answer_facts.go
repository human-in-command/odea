package domain

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"odea/shared/apiv3"
)

type QuestionAnswerFacts struct {
	RequestID          int64
	ActorKind          ActorKind
	ActorUserID        int64
	MessageKind        string
	ThreadState        ThreadState
	AnswerMode         apiv3.QuestionAnswerMode
	MessageAnsweredAt  *time.Time
	MessageWithdrawnAt *time.Time
	Recipient          *QuestionRecipientFact
}

func ValidateQuestionAnswerMode(raw string, isAnnouncement bool, humanRecipientCount int) (apiv3.QuestionAnswerMode, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return apiv3.QuestionAnswerModeAny, nil
	}
	mode := apiv3.QuestionAnswerMode(trimmed)
	if !mode.Valid() {
		return "", InvalidInput(
			apiv3.CodeInvalidField,
			fmt.Sprintf("request.answer_mode %q is not valid.", raw),
			"Use 'any' (default) or 'each'.",
			apiv3.FieldProblem{Name: "request.answer_mode", Problem: "must be 'any' or 'each'"},
		)
	}
	if mode == apiv3.QuestionAnswerModeEach && isAnnouncement {
		return "", InvalidInput(
			apiv3.CodeInvalidField,
			"An announcement cannot use answer_mode 'each'.",
			"Remove answer_mode or omit announcement.",
			apiv3.FieldProblem{Name: "request.answer_mode", Problem: "cannot be combined with announcement"},
		)
	}
	if mode == apiv3.QuestionAnswerModeEach && humanRecipientCount == 0 {
		return "", InvalidInput(
			apiv3.CodeInvalidField,
			"request.answer_mode 'each' requires at least one human recipient.",
			"Address one or more humans or omit answer_mode.",
			apiv3.FieldProblem{Name: "request.answer_mode", Problem: "requires at least one human recipient"},
		)
	}
	return mode, nil
}

func EvaluateQuestionAnswer(facts QuestionAnswerFacts) error {
	if err := evaluateQuestionActorAndThread(facts, "This thread is closed: no more replies allowed.", "Reopen the thread before answering."); err != nil {
		return err
	}
	if err := evaluateQuestionRecipientAccess(facts); err != nil {
		return err
	}
	return evaluateQuestionOpenForRecipient(facts)
}

func EvaluateQuestionClose(facts QuestionAnswerFacts) error {
	if err := evaluateQuestionActorAndThread(facts, "This thread is closed.", "Reopen the thread before closing questions."); err != nil {
		return err
	}
	if err := evaluateQuestionRecipientAccess(facts); err != nil {
		return err
	}
	return evaluateQuestionOpenForRecipient(facts)
}

func EvaluateQuestionRemind(facts QuestionAnswerFacts) error {
	if facts.ActorKind != ActorOperator || facts.ActorUserID <= 0 {
		return Forbidden(
			apiv3.CodeAccessDenied,
			"Only a signed-in human operator can postpone a question.",
			"Authenticate through the web interface.",
		)
	}
	if facts.MessageKind != MessageKindRequest {
		return InvalidInput(apiv3.CodeInvalidField, "Referenced message is not a request.", "Provide a request message ID.")
	}
	if err := evaluateQuestionRecipientAccess(facts); err != nil {
		return err
	}
	return evaluateQuestionOpenForRecipient(facts)
}

func evaluateQuestionActorAndThread(facts QuestionAnswerFacts, closedWhy, closedWhatToDo string) error {
	if facts.ActorKind != ActorOperator || facts.ActorUserID <= 0 {
		return Forbidden(
			apiv3.CodeAccessDenied,
			"Only a signed-in human operator can answer or close a question card.",
			"Authenticate through the web interface.",
		)
	}
	if facts.MessageKind != MessageKindRequest {
		return InvalidInput(apiv3.CodeInvalidField, "Referenced message is not a request.", "Provide a request message ID.")
	}
	if facts.ThreadState == ThreadStateArchived {
		return Conflict(apiv3.CodeThreadArchived, "This thread is archived and read-only.", "Open a new thread instead.")
	}
	if facts.ThreadState == ThreadStateClosed {
		return Conflict(apiv3.CodeThreadClosed, closedWhy, closedWhatToDo)
	}
	return nil
}

func evaluateQuestionRecipientAccess(facts QuestionAnswerFacts) error {
	rec := facts.Recipient
	if rec == nil || !IsHumanAgentType(rec.AgentType) || rec.UserID == nil || *rec.UserID != facts.ActorUserID {
		return Forbidden(
			apiv3.CodeNotRecipient,
			fmt.Sprintf("Request %d is not addressed to the signed-in user.", facts.RequestID),
			"Agent requests are handled by the targeted agent.",
		).WithDetail("request_id", facts.RequestID)
	}
	if rec.LeftAt != nil {
		return Forbidden(
			apiv3.CodeNotRecipient,
			fmt.Sprintf("You left the thread and can no longer act on request %d.", facts.RequestID),
			"Rejoin the thread or ask the agent to open a new question.",
		).WithDetail("request_id", facts.RequestID)
	}
	return nil
}

func evaluateQuestionOpenForRecipient(facts QuestionAnswerFacts) error {
	if facts.MessageWithdrawnAt != nil || facts.MessageAnsweredAt != nil {
		return Conflict(apiv3.CodeAlreadyResolved, "This question has already been answered or closed.", "Refresh For You.")
	}
	rec := facts.Recipient
	if rec != nil && (rec.AnsweredAt != nil || rec.DoneAt != nil) {
		if facts.AnswerMode.Effective() == apiv3.QuestionAnswerModeEach {
			if rec.AnsweredAt == nil {
				return Conflict(apiv3.CodeAlreadyResolved, "You have already closed this question.", "Refresh For You.")
			}
			return Conflict(apiv3.CodeAlreadyResolved, "You have already answered this question.", "Refresh For You.")
		}
		return Conflict(apiv3.CodeAlreadyResolved, "This question has already been answered or closed.", "Refresh For You.")
	}
	return nil
}

func FormatQuestionLeaveUnblockNote(unblocked []QuestionUnblocked) string {
	if len(unblocked) == 0 {
		return ""
	}
	parts := make([]string, 0, len(unblocked))
	for _, item := range unblocked {
		switch {
		case item.ExpectedCount == 0 && item.Mode.Effective() == apiv3.QuestionAnswerModeEach:
			parts = append(parts, fmt.Sprintf("Question #%d unblocked: no remaining human recipients. Nobody answered: the question is withdrawn.", item.RequestID))
		case item.ExpectedCount == 0:
			parts = append(parts, fmt.Sprintf("Question #%d unblocked: no remaining human recipients.", item.RequestID))
		case item.Settled:
			parts = append(parts, fmt.Sprintf("Question #%d unblocked: %d/%d answered (all remaining answers in).", item.RequestID, item.AnsweredCount, item.ExpectedCount))
		case len(item.MissingHandles) > 0:
			parts = append(parts, fmt.Sprintf("Question #%d: %d/%d answered — still waiting for %s.", item.RequestID, item.AnsweredCount, item.ExpectedCount, strings.Join(item.MissingHandles, ", ")))
		default:
			parts = append(parts, fmt.Sprintf("Question #%d updated: %d/%d answered.", item.RequestID, item.AnsweredCount, item.ExpectedCount))
		}
	}
	return strings.Join(parts, " ")
}

func CarriesSystemAnswer(event string, eventData []byte) bool {
	if CarriesDeckAnswer(eventData) || event == string(EventKindQuestionExpired) {
		return true
	}
	unblocks := event == string(MessageEventLeft) || event == string(MessageEventRemoved) ||
		event == string(MessageEventQuestionClosed)
	if !unblocks || len(eventData) == 0 {
		return false
	}
	var data struct {
		UnblockedQuestions []int64 `json:"unblocked_questions"`
	}
	return json.Unmarshal(eventData, &data) == nil && len(data.UnblockedQuestions) > 0
}
