package messaging

import (
	"context"

	"odea/server/internal/domain"
	"time"
)

type DecisionHumanSpeaker struct {
	ID     int64
	Name   string
	Handle string
}

type ThreadMandateSpeakerInfo struct {
	MandateHolder  *int64
	MandateSession *int64
	OwnerUserID    *int64
}

type DecisionParticipantRow struct {
	AgentID     int64
	AgentName   string
	AgentType   string
	MachineName string
}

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

type DecisionRepository interface {
	InsertDecisionRecord(ctx context.Context, in CreateDecisionRecordParams) (int64, error)
	GetCitedMessage(ctx context.Context, messageID int64) (domain.CitedMessage, error)
	GetParticipantReadsFrom(ctx context.Context, threadID, agentID int64, sessionID *int64) (int64, error)
	GetThreadMandateSpeakerInfo(ctx context.Context, threadID int64) (ThreadMandateSpeakerInfo, error)
	ListParticipantsForDecision(ctx context.Context, threadID int64) ([]DecisionParticipantRow, error)
	ListOwnerHumanSpeakers(ctx context.Context, ownerUserID int64) ([]DecisionHumanSpeaker, error)
}
