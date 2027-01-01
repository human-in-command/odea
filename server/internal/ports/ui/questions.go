package ui

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

type UIQuestionActionRow struct {
	ThreadID          int64
	ThreadState       string
	ThreadOwnerUserID *int64
	ThreadTeamID      *int64
	Kind              string
	AnswerMode        domain.QuestionAnswerMode
	AnsweredAt        *time.Time
	WithdrawnAt       *time.Time
	RawOptions        []byte
	ExpiresAt         *time.Time
}

type AnswerUIQuestionTxParams struct {
	RequestID         int64
	ThreadID          int64
	ThreadOwnerUserID *int64
	ThreadTeamID      *int64
	HumanAgentID      int64
	UserID            int64
	OptionsJSON       []byte
	AnswerText        *string
	MessageContent    string
	ResultSummary     string
	Now               time.Time
}

type CloseUIQuestionTxParams struct {
	RequestID         int64
	ThreadID          int64
	ThreadOwnerUserID *int64
	ThreadTeamID      *int64
	HumanAgentID      int64
	Reason            string
	SystemContent     string
	EventDataJSON     []byte
	Now               time.Time
}

type UIQuestionsRepository interface {
	GetUIQuestionForAction(ctx context.Context, userID, requestID int64) (UIQuestionActionRow, error)
	ResolveHumanRecipientForRequest(ctx context.Context, userID, requestID int64) (int64, string, error)
	GetHumanRecipientForRequest(ctx context.Context, userID, requestID int64) (domain.QuestionRecipientFact, error)
	AnswerUIQuestionTx(ctx context.Context, params AnswerUIQuestionTxParams) (AnswerUIQuestionOutcome, error)
	CloseUIQuestionTx(ctx context.Context, params CloseUIQuestionTxParams) (CloseUIQuestionOutcome, error)
}

type SetQuestionReminderParams struct {
	RequestID         int64
	UserID            int64
	ThreadID          int64
	ThreadOwnerUserID *int64
	ThreadTeamID      *int64
	HumanAgentID      int64
	RemindAt          time.Time
	SystemContent     string
	EventDataJSON     []byte
	Now               time.Time
}

type QuestionReminderRepository interface {
	// The reminder and its system line are written atomically; returns the system message ID.
	SetQuestionReminderTx(ctx context.Context, p SetQuestionReminderParams) (int64, error)
}
