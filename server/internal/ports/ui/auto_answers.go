package ui

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

type CorrectAutoAnswerParams struct {
	RequestID         int64
	ThreadID          int64
	ThreadOwnerUserID *int64
	ThreadTeamID      *int64
	HumanAgentID      int64
	MessageContent    string
	ResultSummary     string
	EventDataJSON     []byte
	Now               time.Time
}

type AutoAnswerSettingsRepository interface {
	GetAutoAnswerThreshold(ctx context.Context, userID int64) (domain.AutoAnswerSetting, error)
	// The time of the last change moves only when the value changes.
	SetAutoAnswerThreshold(ctx context.Context, userID int64, threshold domain.AutoAnswerThreshold, now time.Time) error
	CountAutoAnswerFigures(ctx context.Context, userID int64, minConfidence int) (domain.AutoAnswerFigures, error)
}

type AutoAnswerRepository interface {
	LoadAutoAnswerFacts(ctx context.Context, requestIDs []int64) (map[int64]domain.AutoAnswerFacts, error)
	// Reads the thresholds even when the card no longer waits.
	// The project is the surviving one after a merge; only the Global, Project and ProjectID fields are set.
	LoadAutoAnswerSettings(ctx context.Context, requestID, userID int64) (domain.AutoAnswerFacts, error)
	// Returns false when the card is no longer pending and has no auto answer.
	HoldAutoAnswerTx(ctx context.Context, requestID int64, plannedAt time.Time) (domain.AutoAnswerStatus, bool, error)
	// GetAutoAnswerRecord returns domain.ErrNotFound when the card has none.
	GetAutoAnswerRecord(ctx context.Context, requestID int64) (domain.AutoAnswerRecord, error)
	LoadAutoAnswerCorrectionFacts(ctx context.Context, requestID int64, record domain.AutoAnswerRecord) (domain.AutoAnswerCorrectionFacts, error)
	// CorrectAutoAnswerTx reports false when the answer was no longer "sent".
	CorrectAutoAnswerTx(ctx context.Context, params CorrectAutoAnswerParams) (int64, bool, error)
}
