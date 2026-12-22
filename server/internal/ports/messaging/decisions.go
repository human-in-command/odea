package messaging

import (
	"context"

	"odea/server/internal/domain"
	"time"
)

// DecisionHumanSpeaker is the human participant a decision is attributed to.
type DecisionHumanSpeaker struct {
	ID     int64
	Name   string
	Handle string
}

// ThreadMandateSpeakerInfo holds thread mandate and ownership metadata used to
// authorize and resolve a decision speaker.
type ThreadMandateSpeakerInfo struct {
	MandateHolder  *int64
	MandateSession *int64
	OwnerUserID    *int64
}

// DecisionParticipantRow is a live participant row returned when resolving
// decision speakers.
type DecisionParticipantRow struct {
	AgentID     int64
	AgentName   string
	AgentType   string
	MachineName string
}

// CreateDecisionRecordParams holds the column values for inserting a decision.
type CreateDecisionRecordParams struct {
	ThreadID    int64
	Text        string
	SaidByHuman bool
	AuthorAgent int64
	SessionID   *int64
	MessageID   *int64
	SaidByAgent *int64
	CreatedAt   time.Time
}

// DecisionRepository persists and validates thread decision records and speaker lookups.
type DecisionRepository interface {
	InsertDecisionRecord(ctx context.Context, in CreateDecisionRecordParams) (int64, error)
	// GetCitedMessage returns the thread of a cited message, and whether it is
	// an automatic answer or a card whose standing answer is one.
	GetCitedMessage(ctx context.Context, messageID int64) (domain.CitedMessage, error)
	GetParticipantReadsFrom(ctx context.Context, threadID, agentID int64, sessionID *int64) (int64, error)
	GetThreadMandateSpeakerInfo(ctx context.Context, threadID int64) (ThreadMandateSpeakerInfo, error)
	ListParticipantsForDecision(ctx context.Context, threadID int64) ([]DecisionParticipantRow, error)
	ListOwnerHumanSpeakers(ctx context.Context, ownerUserID int64) ([]DecisionHumanSpeaker, error)
}
