package ui

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"odea/server/internal/domain"
	uiports "odea/server/internal/ports/ui"
	"odea/shared/apiv3"
)

type AnswerUIQuestionInput struct {
	RequestID  int64
	Options    []int
	AnswerText string
}

type AnswerUIQuestionResult struct {
	RequestID      int64
	ThreadID       int64
	ReplyMessageID int64
	AuthorHandle   string
	Content        string
	Options        []int
	AnswerText     string
	AnsweredAt     time.Time
	Settled        bool
	AnswerState    *apiv3.QuestionAnswerState
}

type CloseUIQuestionResult struct {
	RequestID       int64
	ThreadID        int64
	Reason          string
	WithdrawnAt     time.Time
	WithdrawnBy     string
	SystemMessageID int64
	Settled         bool
	Withdrawn       bool
	AnswerState     *domain.QuestionAnswerState
}

// AnswerUIQuestion validates and records a human operator's answer to a pending question.
func (s *Service) AnswerUIQuestion(ctx context.Context, actor domain.Actor, in AnswerUIQuestionInput) (AnswerUIQuestionResult, error) {
	if in.RequestID <= 0 {
		return AnswerUIQuestionResult{}, domain.InvalidInput(apiv3.CodeInvalidField, "request_id must be a positive integer.", "Provide a valid request_id.")
	}
	answerText := strings.TrimSpace(in.AnswerText)
	if len(in.Options) == 0 && answerText == "" {
		return AnswerUIQuestionResult{}, domain.InvalidInput(apiv3.CodeInvalidField, "Either options or body must be provided.", "Select an option or enter a text answer.")
	}

	question, err := s.stores.Questions.GetUIQuestionForAction(ctx, actor.UserID, in.RequestID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return AnswerUIQuestionResult{}, domain.NotFound(apiv3.CodeNotFound, "Question was not found.", "Verify request_id.")
		}
		return AnswerUIQuestionResult{}, fmt.Errorf("load question %d: %w", in.RequestID, err)
	}
	recipient, err := s.loadHumanRecipientFact(ctx, actor.UserID, in.RequestID)
	if err != nil {
		return AnswerUIQuestionResult{}, err
	}
	if err := domain.EvaluateQuestionAnswer(questionAnswerFactsOf(actor, in.RequestID, question, recipient)); err != nil {
		return AnswerUIQuestionResult{}, err
	}

	msgContent, err := buildUIAnswerContent(question.RawOptions, in.Options, answerText)
	if err != nil {
		return AnswerUIQuestionResult{}, err
	}

	var optsJSON []byte
	if len(in.Options) > 0 {
		optsJSON, _ = json.Marshal(in.Options)
	}
	var answerTextPtr *string
	if answerText != "" {
		answerTextPtr = &answerText
	}

	now := s.clock.Now().UTC()
	outcome, err := s.stores.Questions.AnswerUIQuestionTx(ctx, uiports.AnswerUIQuestionTxParams{
		RequestID:         in.RequestID,
		ThreadID:          question.ThreadID,
		ThreadOwnerUserID: question.ThreadOwnerUserID,
		ThreadTeamID:      question.ThreadTeamID,
		HumanAgentID:      recipient.AgentID,
		UserID:            actor.UserID,
		OptionsJSON:       optsJSON,
		AnswerText:        answerTextPtr,
		MessageContent:    msgContent,
		ResultSummary:     domain.TruncateRunes(msgContent, 300),
		Now:               now,
	})
	if err != nil {
		return AnswerUIQuestionResult{}, err
	}
	if outcome.NotRecipient {
		return AnswerUIQuestionResult{}, domain.Forbidden(
			apiv3.CodeNotRecipient,
			fmt.Sprintf("Request %d is not addressed to the signed-in user.", in.RequestID),
			"Agent requests are handled by the targeted agent.",
		).WithDetail("request_id", in.RequestID)
	}
	if outcome.AlreadyResolved {
		return AnswerUIQuestionResult{}, domain.Conflict(apiv3.CodeAlreadyResolved, "This question has already been answered or closed.", "Refresh For You.")
	}

	return AnswerUIQuestionResult{
		RequestID:      in.RequestID,
		ThreadID:       question.ThreadID,
		ReplyMessageID: outcome.ReplyMessageID,
		AuthorHandle:   domain.FormatHumanHandle(recipient.AgentName),
		Content:        msgContent,
		Options:        in.Options,
		AnswerText:     answerText,
		AnsweredAt:     now,
		Settled:        outcome.Settled,
		AnswerState:    outcome.AnswerState,
	}, nil
}

// CloseUIQuestion withdraws a pending question on behalf of the signed-in human recipient.
func (s *Service) CloseUIQuestion(ctx context.Context, actor domain.Actor, requestID int64, comment string) (CloseUIQuestionResult, error) {
	reason := strings.TrimSpace(comment)
	if reason == "" {
		reason = "Closed by human"
	}
	reason = domain.TruncateRunes(reason, 200)

	question, err := s.stores.Questions.GetUIQuestionForAction(ctx, actor.UserID, requestID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return CloseUIQuestionResult{}, domain.NotFound(apiv3.CodeNotFound, "Question not found.", "Verify request_id.")
		}
		return CloseUIQuestionResult{}, fmt.Errorf("load question %d: %w", requestID, err)
	}
	if question.Kind != "request" {
		return CloseUIQuestionResult{}, domain.NotFound(apiv3.CodeNotFound, "Question not found.", "Verify request_id.")
	}
	recipient, err := s.loadHumanRecipientFact(ctx, actor.UserID, requestID)
	if err != nil {
		return CloseUIQuestionResult{}, err
	}
	if err := domain.EvaluateQuestionClose(questionAnswerFactsOf(actor, requestID, question, recipient)); err != nil {
		return CloseUIQuestionResult{}, err
	}

	humanHandle := domain.FormatHumanHandle(recipient.AgentName)
	now := s.clock.Now().UTC()
	closed := domain.QuestionClosedEvent{Actor: domain.EventActorOf(actor, humanHandle), RequestID: requestID}
	line := fmt.Sprintf("Question #%d closed by %s: %s", requestID, humanHandle, reason)
	if question.AnswerMode.Effective() == apiv3.QuestionAnswerModeEach {
		// The count changes: the asking agent has to act on this line.
		closed.UnblockedQuestions = []int64{requestID}
		line = fmt.Sprintf("%s closed question #%d without answering: %s.", humanHandle, requestID, reason)
	}
	_, evData, err := domain.EncodeEventFields(closed)
	if err != nil {
		return CloseUIQuestionResult{}, err
	}
	outcome, err := s.stores.Questions.CloseUIQuestionTx(ctx, uiports.CloseUIQuestionTxParams{
		RequestID:         requestID,
		ThreadID:          question.ThreadID,
		ThreadOwnerUserID: question.ThreadOwnerUserID,
		ThreadTeamID:      question.ThreadTeamID,
		HumanAgentID:      recipient.AgentID,
		Reason:            reason,
		SystemContent:     line,
		EventDataJSON:     evData,
		Now:               now,
	})
	if err != nil {
		return CloseUIQuestionResult{}, err
	}
	if outcome.NotRecipient {
		return CloseUIQuestionResult{}, domain.Forbidden(
			apiv3.CodeNotRecipient,
			fmt.Sprintf("Request %d is not addressed to the signed-in user.", requestID),
			"Agent requests are handled by the targeted agent.",
		).WithDetail("request_id", requestID)
	}
	if outcome.AlreadyResolved {
		return CloseUIQuestionResult{}, domain.Conflict(apiv3.CodeAlreadyResolved, "This question has already been answered or closed.", "Refresh For You.")
	}

	return CloseUIQuestionResult{
		RequestID:       requestID,
		ThreadID:        question.ThreadID,
		Reason:          reason,
		WithdrawnAt:     now,
		WithdrawnBy:     humanHandle,
		SystemMessageID: outcome.SystemMessageID,
		Settled:         outcome.Settled,
		Withdrawn:       outcome.Withdrawn,
		AnswerState:     outcome.AnswerState,
	}, nil
}

func (s *Service) loadHumanRecipientFact(ctx context.Context, userID, requestID int64) (*domain.QuestionRecipientFact, error) {
	fact, err := s.stores.Questions.GetHumanRecipientForRequest(ctx, userID, requestID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, nil
		}
		return nil, fmt.Errorf("lookup human recipient for request %d: %w", requestID, err)
	}
	return &fact, nil
}

func questionAnswerFactsOf(actor domain.Actor, requestID int64, question uiports.UIQuestionActionRow, recipient *domain.QuestionRecipientFact) domain.QuestionAnswerFacts {
	return domain.QuestionAnswerFacts{
		RequestID:          requestID,
		ActorKind:          actor.Kind,
		ActorUserID:        actor.UserID,
		MessageKind:        question.Kind,
		ThreadState:        domain.ThreadState(question.ThreadState),
		AnswerMode:         question.AnswerMode,
		MessageAnsweredAt:  question.AnsweredAt,
		MessageWithdrawnAt: question.WithdrawnAt,
		Recipient:          recipient,
	}
}

func (s *Service) resolveHumanRecipient(ctx context.Context, userID, requestID int64) (int64, string, error) {
	agentID, handle, err := s.stores.Questions.ResolveHumanRecipientForRequest(ctx, userID, requestID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return 0, "", domain.Forbidden(
				apiv3.CodeNotRecipient,
				fmt.Sprintf("Request %d is not addressed to the signed-in user.", requestID),
				"Agent requests are handled by the targeted agent.",
			).WithDetail("request_id", requestID)
		}
		return 0, "", fmt.Errorf("lookup human recipient for request %d: %w", requestID, err)
	}
	return agentID, handle, nil
}

func checkQuestionThreadWritable(state, closedWhy, closedWhatToDo string) error {
	if state == "archived" {
		return domain.Conflict(apiv3.CodeThreadArchived, "This thread is archived and read-only.", "Open a new thread instead.")
	}
	if state == "closed" {
		return domain.Conflict(apiv3.CodeThreadClosed, closedWhy, closedWhatToDo)
	}
	return nil
}

func buildUIAnswerContent(rawOptions []byte, chosen []int, answerText string) (string, error) {
	var optLabels []string
	if len(rawOptions) > 0 {
		_ = json.Unmarshal(rawOptions, &optLabels)
	}
	parts := make([]string, 0, len(chosen)+1)
	for _, idx := range chosen {
		if idx < 0 || idx >= len(optLabels) {
			return "", domain.InvalidInput(
				apiv3.CodeInvalidField,
				fmt.Sprintf("Option index %d is out of range.", idx),
				"Provide valid 0-based option indices.",
				apiv3.FieldProblem{Name: "options", Problem: "contains out-of-range index"},
			)
		}
		parts = append(parts, optLabels[idx])
	}
	if answerText != "" {
		parts = append(parts, answerText)
	}
	msgContent := strings.Join(parts, " — ")
	if msgContent == "" {
		return "Answered.", nil
	}
	return msgContent, nil
}
