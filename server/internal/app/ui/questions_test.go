package ui

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
	uiports "odea/server/internal/ports/ui"
	"odea/shared/apiv3"
)

type stubUIQuestionsRepo struct {
	question        uiports.UIQuestionActionRow
	questionErr     error
	recipientID     int64
	recipientHandle string
	recipientFact   *domain.QuestionRecipientFact
	recipientErr    error
	answerMsgID     int64
	answerResolved  bool
	answerNotRecip  bool
	answerSettled   bool
	answerState     *apiv3.QuestionAnswerState
	answerErr       error
	gotAnswerParams uiports.AnswerUIQuestionTxParams
	closeMsgID      int64
	closeResolved   bool
	closeNotRecip   bool
	closeErr        error
	gotCloseParams  uiports.CloseUIQuestionTxParams
}

func (s *stubUIQuestionsRepo) GetUIQuestionForAction(context.Context, int64, int64) (uiports.UIQuestionActionRow, error) {
	return s.question, s.questionErr
}
func (s *stubUIQuestionsRepo) ResolveHumanRecipientForRequest(context.Context, int64, int64) (int64, string, error) {
	return s.recipientID, s.recipientHandle, s.recipientErr
}
func (s *stubUIQuestionsRepo) GetHumanRecipientForRequest(_ context.Context, userID, _ int64) (domain.QuestionRecipientFact, error) {
	if s.recipientErr != nil {
		return domain.QuestionRecipientFact{}, s.recipientErr
	}
	if s.recipientFact != nil {
		return *s.recipientFact, nil
	}
	name := strings.TrimSuffix(s.recipientHandle, "@odea")
	uid := userID
	return domain.QuestionRecipientFact{
		AgentID:   s.recipientID,
		UserID:    &uid,
		AgentName: name,
		AgentType: domain.AgentTypeHuman,
	}, nil
}
func (s *stubUIQuestionsRepo) AnswerUIQuestionTx(_ context.Context, params uiports.AnswerUIQuestionTxParams) (uiports.AnswerUIQuestionOutcome, error) {
	s.gotAnswerParams = params
	return uiports.AnswerUIQuestionOutcome{
		ReplyMessageID:  s.answerMsgID,
		AlreadyResolved: s.answerResolved,
		NotRecipient:    s.answerNotRecip,
		Settled:         s.answerSettled,
		AnswerState:     s.answerState,
	}, s.answerErr
}
func (s *stubUIQuestionsRepo) CloseUIQuestionTx(_ context.Context, p uiports.CloseUIQuestionTxParams) (uiports.CloseUIQuestionOutcome, error) {
	s.gotCloseParams = p
	return uiports.CloseUIQuestionOutcome{SystemMessageID: s.closeMsgID, AlreadyResolved: s.closeResolved, NotRecipient: s.closeNotRecip}, s.closeErr
}
func assertUIQuestionErrCode(t *testing.T, err error, wantStatus int, wantCode apiv3.RefusalCode) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected error (status=%d code=%s), got nil", wantStatus, wantCode)
	}
	var ref *domain.Refusal
	if !errors.As(err, &ref) {
		t.Fatalf("expected *domain.Refusal, got %T: %v", err, err)
	}
	if ref.HTTPStatus() != wantStatus || ref.Code != wantCode {
		t.Fatalf("got status=%d code=%s, want status=%d code=%s (msg=%s)", ref.HTTPStatus(), ref.Code, wantStatus, wantCode, ref.Why)
	}
}

func TestAnswerUIQuestionValidationAndErrors(t *testing.T) {
	now := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	actor := domain.Actor{Kind: domain.ActorOperator, UserID: 7}
	resolvedAt := now.Add(-time.Minute)

	cases := []struct {
		name       string
		repo       *stubUIQuestionsRepo
		in         AnswerUIQuestionInput
		wantStatus int
		wantCode   apiv3.RefusalCode
	}{
		{"invalid request id", &stubUIQuestionsRepo{}, AnswerUIQuestionInput{RequestID: 0, AnswerText: "ok"}, 422, apiv3.CodeInvalidField},
		{"empty body and options", &stubUIQuestionsRepo{}, AnswerUIQuestionInput{RequestID: 10, AnswerText: "   "}, 422, apiv3.CodeInvalidField},
		{"not found", &stubUIQuestionsRepo{questionErr: domain.ErrNotFound}, AnswerUIQuestionInput{RequestID: 10, AnswerText: "yes"}, 404, apiv3.CodeNotFound},
		{"non request", &stubUIQuestionsRepo{question: uiports.UIQuestionActionRow{Kind: "message"}}, AnswerUIQuestionInput{RequestID: 10, AnswerText: "yes"}, 422, apiv3.CodeInvalidField},
		{"already answered", &stubUIQuestionsRepo{question: uiports.UIQuestionActionRow{Kind: "request", AnsweredAt: &resolvedAt}}, AnswerUIQuestionInput{RequestID: 10, AnswerText: "yes"}, 409, apiv3.CodeAlreadyResolved},
		{"archived thread", &stubUIQuestionsRepo{question: uiports.UIQuestionActionRow{Kind: "request", ThreadState: "archived"}}, AnswerUIQuestionInput{RequestID: 10, AnswerText: "yes"}, 409, apiv3.CodeThreadArchived},
		{"closed thread", &stubUIQuestionsRepo{question: uiports.UIQuestionActionRow{Kind: "request", ThreadState: "closed"}}, AnswerUIQuestionInput{RequestID: 10, AnswerText: "yes"}, 409, apiv3.CodeThreadClosed},
		{"not recipient", &stubUIQuestionsRepo{question: uiports.UIQuestionActionRow{Kind: "request", ThreadState: "open"}, recipientErr: domain.ErrNotFound}, AnswerUIQuestionInput{RequestID: 10, AnswerText: "yes"}, 403, apiv3.CodeNotRecipient},
		{"option out of range", &stubUIQuestionsRepo{question: uiports.UIQuestionActionRow{Kind: "request", ThreadState: "open", RawOptions: []byte(`["A"]`)}, recipientID: 5, recipientHandle: "op@odea"}, AnswerUIQuestionInput{RequestID: 10, Options: []int{2}}, 422, apiv3.CodeInvalidField},
		{"concurrent tx resolved", &stubUIQuestionsRepo{question: uiports.UIQuestionActionRow{Kind: "request", ThreadState: "open"}, recipientID: 5, recipientHandle: "op@odea", answerResolved: true}, AnswerUIQuestionInput{RequestID: 10, AnswerText: "yes"}, 409, apiv3.CodeAlreadyResolved},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc := NewService(Stores{Questions: tc.repo}, ports.NewFakeClock(now), "test")
			_, err := svc.AnswerUIQuestion(context.Background(), actor, tc.in)
			assertUIQuestionErrCode(t, err, tc.wantStatus, tc.wantCode)
		})
	}
}

func TestAnswerUIQuestionHappyPath(t *testing.T) {
	now := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	repo := &stubUIQuestionsRepo{
		question: uiports.UIQuestionActionRow{
			ThreadID:    101,
			ThreadState: "open",
			Kind:        "request",
			RawOptions:  []byte(`["Approve","Reject"]`),
		},
		recipientID:     42,
		recipientHandle: "operator@odea",
		answerMsgID:     900,
	}
	svc := NewService(Stores{Questions: repo}, ports.NewFakeClock(now), "test")
	res, err := svc.AnswerUIQuestion(context.Background(), domain.Actor{Kind: domain.ActorOperator, UserID: 7}, AnswerUIQuestionInput{
		RequestID:  201,
		Options:    []int{0},
		AnswerText: "  looks good  ",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.ReplyMessageID != 900 || res.Content != "Approve — looks good" || res.AuthorHandle != "operator@odea" {
		t.Fatalf("unexpected result: %+v", res)
	}
	if string(repo.gotAnswerParams.OptionsJSON) != "[0]" || *repo.gotAnswerParams.AnswerText != "looks good" {
		t.Fatalf("unexpected tx params: %+v", repo.gotAnswerParams)
	}
}

func TestCloseUIQuestion(t *testing.T) {
	now := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	actor := domain.Actor{Kind: domain.ActorOperator, UserID: 7}

	t.Run("non-request maps to 404", func(t *testing.T) {
		svc := NewService(Stores{Questions: &stubUIQuestionsRepo{question: uiports.UIQuestionActionRow{Kind: "message"}}}, ports.NewFakeClock(now), "test")
		_, err := svc.CloseUIQuestion(context.Background(), actor, 201, "")
		assertUIQuestionErrCode(t, err, 404, apiv3.CodeNotFound)
	})

	t.Run("closed thread returns 409", func(t *testing.T) {
		svc := NewService(Stores{Questions: &stubUIQuestionsRepo{question: uiports.UIQuestionActionRow{Kind: "request", ThreadState: "closed"}}}, ports.NewFakeClock(now), "test")
		_, err := svc.CloseUIQuestion(context.Background(), actor, 201, "")
		assertUIQuestionErrCode(t, err, 409, apiv3.CodeThreadClosed)
	})

	t.Run("not recipient returns 403", func(t *testing.T) {
		svc := NewService(Stores{Questions: &stubUIQuestionsRepo{question: uiports.UIQuestionActionRow{Kind: "request", ThreadState: "open"}, recipientErr: domain.ErrNotFound}}, ports.NewFakeClock(now), "test")
		_, err := svc.CloseUIQuestion(context.Background(), actor, 201, "")
		assertUIQuestionErrCode(t, err, 403, apiv3.CodeNotRecipient)
	})

	t.Run("default reason and truncation", func(t *testing.T) {
		repo := &stubUIQuestionsRepo{
			question:        uiports.UIQuestionActionRow{ThreadID: 101, ThreadState: "open", Kind: "request"},
			recipientID:     42,
			recipientHandle: "operator@odea",
			closeMsgID:      901,
		}
		svc := NewService(Stores{Questions: repo}, ports.NewFakeClock(now), "test")
		res, err := svc.CloseUIQuestion(context.Background(), actor, 201, "   ")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if res.Reason != "Closed by human" || res.SystemMessageID != 901 {
			t.Fatalf("unexpected result: %+v", res)
		}

		longComment := strings.Repeat("a", 250)
		res, err = svc.CloseUIQuestion(context.Background(), actor, 201, longComment)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(res.Reason) != 200 {
			t.Fatalf("reason len = %d, want 200", len(res.Reason))
		}
	})
}

func (s *stubUIQuestionsRepo) SetQuestionReminderTx(context.Context, uiports.SetQuestionReminderParams) (int64, error) {
	return 0, nil
}
