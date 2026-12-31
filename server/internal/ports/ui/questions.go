package ui

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

// UIQuestionActionRow holds the question message and parent thread metadata
// needed to validate and execute answer or close actions.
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

// AnswerUIQuestionTxParams holds the parameters for AnswerUIQuestionTx.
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

// CloseUIQuestionTxParams holds the parameters for CloseUIQuestionTx.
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

// UIQuestionsRepository provides persistence for UI question answers and closures.
type UIQuestionsRepository interface {
	GetUIQuestionForAction(ctx context.Context, userID, requestID int64) (UIQuestionActionRow, error)
	ResolveHumanRecipientForRequest(ctx context.Context, userID, requestID int64) (int64, string, error)
	GetHumanRecipientForRequest(ctx context.Context, userID, requestID int64) (domain.QuestionRecipientFact, error)
	AnswerUIQuestionTx(ctx context.Context, params AnswerUIQuestionTxParams) (AnswerUIQuestionOutcome, error)
	CloseUIQuestionTx(ctx context.Context, params CloseUIQuestionTxParams) (CloseUIQuestionOutcome, error)
}

// SetQuestionReminderParams holds the parameters for SetQuestionReminderTx.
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

// QuestionReminderRepository stores the per-person "Remind me" times of question cards.
type QuestionReminderRepository interface {
	// SetQuestionReminderTx upserts the reminder and writes one plain system line
	// in the thread, atomically. It returns the system message ID.
	SetQuestionReminderTx(ctx context.Context, p SetQuestionReminderParams) (int64, error)
}
