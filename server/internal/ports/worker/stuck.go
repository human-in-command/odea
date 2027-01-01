package worker

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

type ActiveSession struct {
	SessionID        int64
	Code             string
	AgentName        string
	AgentType        string
	MachineName      string
	Adapter          string
	StartedAt        time.Time
	LastOwnMessageAt *time.Time
}

type MessageNotReceivedCandidate struct {
	SessionID        int64
	AgentID          int64
	Code             string
	AgentName        string
	MachineName      string
	Adapter          string
	AgentType        string
	LastSeenAt       time.Time
	ThreadID         int64
	LaggingMessageID int64
	LaggingSince     time.Time
	ReceivedUpto     int64
	// Advanced by AdvanceDeliveryCursor when the connector takes a message, acknowledging it at once.
	// A message above the cursor (LaggingMessageID > InboxMsgCursor) is delivered, waiting for the agent; at or below it, it has been taken.
	InboxMsgCursor int64
}

type StuckSessionRepository interface {
	ListOpenSessionsForStuckCheck(ctx context.Context) ([]ActiveSession, error)
	ListMessageNotReceivedCandidates(ctx context.Context, now time.Time, maxOnlineAge time.Duration) ([]MessageNotReceivedCandidate, error)
	PostMessageNotReceivedAlertLine(ctx context.Context, threadID, sessionID int64, body string, now time.Time) (int64, error)
}

type IncidentStore interface {
	CountRecentSessionIncidents(ctx context.Context, since time.Time, kinds []string) ([]domain.SessionIncidentCount, error)
	HasRecentStuckAlert(ctx context.Context, sessionID int64, reason string, since time.Time) (bool, error)
	InsertIncidents(ctx context.Context, incidents []domain.ConnectorIncident) ([]domain.ConnectorIncident, error)
}

type IncidentMetrics interface {
	IncConnectorIncident(kind, severity string)
	IncStuckSession(reason string)
}
