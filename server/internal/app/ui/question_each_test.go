package ui

import (
	"context"
	"strings"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
	uiports "odea/server/internal/ports/ui"
	"odea/shared/apiv3"
)

func eachRecipient(userID int64) *domain.QuestionRecipientFact {
	return &domain.QuestionRecipientFact{AgentID: 5, UserID: &userID, AgentName: "op", AgentType: domain.AgentTypeHuman}
}

func eachQuestionRow() uiports.UIQuestionActionRow {
	return uiports.UIQuestionActionRow{Kind: "request", ThreadState: "open", AnswerMode: apiv3.QuestionAnswerModeEach}
}

func TestAnswerEachPersonQuestion(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	actor := domain.Actor{Kind: domain.ActorOperator, UserID: 7}
	answer := AnswerUIQuestionInput{RequestID: 201, AnswerText: "yes"}

	partial := &stubUIQuestionsRepo{
		question: eachQuestionRow(), recipientFact: eachRecipient(7), answerMsgID: 900,
		answerState: &apiv3.QuestionAnswerState{Mode: apiv3.QuestionAnswerModeEach, AnsweredCount: 1, ExpectedCount: 2},
	}
	res, err := NewService(Stores{Questions: partial}, ports.NewFakeClock(now), "test").AnswerUIQuestion(context.Background(), actor, answer)
	if err != nil || res.Settled || res.AnswerState == nil || res.AnswerState.AnsweredCount != 1 {
		t.Fatalf("partial: %+v %v", res, err)
	}

	twice := eachRecipient(7)
	twice.AnsweredAt = &now
	repo := &stubUIQuestionsRepo{question: eachQuestionRow(), recipientFact: twice}
	_, err = NewService(Stores{Questions: repo}, ports.NewFakeClock(now), "test").AnswerUIQuestion(context.Background(), actor, answer)
	assertUIQuestionErrCode(t, err, 409, apiv3.CodeAlreadyResolved)

	refused := &stubUIQuestionsRepo{question: eachQuestionRow(), recipientFact: eachRecipient(7), answerNotRecip: true}
	_, err = NewService(Stores{Questions: refused}, ports.NewFakeClock(now), "test").AnswerUIQuestion(context.Background(), actor, answer)
	assertUIQuestionErrCode(t, err, 403, apiv3.CodeNotRecipient)
}

func TestRemindQuestionChecksTheRecipient(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	actor := domain.Actor{Kind: domain.ActorOperator, UserID: 7}
	left := eachRecipient(7)
	left.LeftAt = &now
	for name, fact := range map[string]*domain.QuestionRecipientFact{"left": left, "someone else": eachRecipient(8)} {
		repo := &stubUIQuestionsRepo{question: eachQuestionRow(), recipientFact: fact}
		svc := NewService(Stores{Questions: repo, QuestionReminders: repo}, ports.NewFakeClock(now), "test")
		if _, err := svc.RemindUIQuestion(context.Background(), actor, 201, "1h"); err == nil {
			t.Errorf("%s: a reminder was accepted", name)
		}
	}
}

func TestRemindTimedQuestionIsRefused(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 31, 10, 0, 0, 0, time.UTC)
	later := now.Add(time.Hour)
	question := eachQuestionRow()
	question.ExpiresAt = &later
	repo := &stubUIQuestionsRepo{question: question, recipientFact: eachRecipient(7)}
	svc := NewService(Stores{Questions: repo, QuestionReminders: repo}, ports.NewFakeClock(now), "test")
	_, err := svc.RemindUIQuestion(context.Background(), domain.Actor{Kind: domain.ActorOperator, UserID: 7}, 201, "1h")
	assertUIQuestionErrCode(t, err, 422, apiv3.CodeInvalidField)
}

func TestCloseEachPersonQuestionSaysWhoDidNotAnswer(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	actor := domain.Actor{Kind: domain.ActorOperator, UserID: 7}
	repo := &stubUIQuestionsRepo{question: eachQuestionRow(), recipientFact: eachRecipient(7), closeMsgID: 9}
	svc := NewService(Stores{Questions: repo}, ports.NewFakeClock(now), "test")
	if _, err := svc.CloseUIQuestion(context.Background(), actor, 201, "not for me"); err != nil {
		t.Fatalf("close: %v", err)
	}
	line := repo.gotCloseParams
	if !strings.Contains(line.SystemContent, "without answering") || !domain.CarriesSystemAnswer("question_closed", line.EventDataJSON) {
		t.Errorf("close line = %q %s", line.SystemContent, line.EventDataJSON)
	}
	repo.closeNotRecip = true
	_, err := svc.CloseUIQuestion(context.Background(), actor, 201, "")
	assertUIQuestionErrCode(t, err, 403, apiv3.CodeNotRecipient)
}
