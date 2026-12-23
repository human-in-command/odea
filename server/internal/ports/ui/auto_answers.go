package ui

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

// CorrectAutoAnswerParams holds what CorrectAutoAnswerTx writes.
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

// AutoAnswerSettingsRepository stores the global threshold and counts the
// figures that go with it.
type AutoAnswerSettingsRepository interface {
	GetAutoAnswerThreshold(ctx context.Context, userID int64) (domain.AutoAnswerSetting, error)
	// SetAutoAnswerThreshold stores the threshold; the time of the last change
	// moves only when the value changes.
	SetAutoAnswerThreshold(ctx context.Context, userID int64, threshold domain.AutoAnswerThreshold, now time.Time) error
	// CountAutoAnswerFigures counts what the person chose on the cards at or
	// above minConfidence that they answered themselves.
	CountAutoAnswerFigures(ctx context.Context, userID int64, minConfidence int) (domain.AutoAnswerFigures, error)
}

// AutoAnswerRepository stores the holds and the corrections of automatic
// answers.
type AutoAnswerRepository interface {
	// LoadAutoAnswerFacts reads the facts of the given cards that still wait.
	LoadAutoAnswerFacts(ctx context.Context, requestIDs []int64) (map[int64]domain.AutoAnswerFacts, error)
	// LoadAutoAnswerSettings reads the thresholds that govern a card for the given
	// person, whether or not the card still waits: that person's global threshold,
	// and the card's project when the person owns it (after a merge, the surviving
	// one). Only the Global, Project and ProjectID fields are set.
	LoadAutoAnswerSettings(ctx context.Context, requestID, userID int64) (domain.AutoAnswerFacts, error)
	// HoldAutoAnswerTx takes a pending card for its person. It returns the
	// status of the card's auto answer, or false when the card is no longer
	// pending and has none.
	HoldAutoAnswerTx(ctx context.Context, requestID int64, plannedAt time.Time) (domain.AutoAnswerStatus, bool, error)
	// GetAutoAnswerRecord returns domain.ErrNotFound when the card has none.
	GetAutoAnswerRecord(ctx context.Context, requestID int64) (domain.AutoAnswerRecord, error)
	LoadAutoAnswerCorrectionFacts(ctx context.Context, requestID int64, record domain.AutoAnswerRecord) (domain.AutoAnswerCorrectionFacts, error)
	// CorrectAutoAnswerTx reports false when the answer was no longer "sent".
	CorrectAutoAnswerTx(ctx context.Context, params CorrectAutoAnswerParams) (int64, bool, error)
}
