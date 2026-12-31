package worker

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

// ActiveSession holds an open non-human session evaluated by the stuck-session detector.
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

// MessageNotReceivedCandidate is one open, online session whose thread
// receipts lag behind a message of one open thread, with the facts needed
// to judge the delivery lag (#1039).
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
	// InboxMsgCursor is the session's delivery cursor, advanced by
	// AdvanceDeliveryCursor when the connector takes a message (acknowledging
	// it at the same time). A message above the cursor
	// (LaggingMessageID > InboxMsgCursor) is delivered: delivered to a live
	// session's inbox, waiting to be served by the agent. A message at or
	// below the cursor has been taken.
	InboxMsgCursor int64
}

// StuckSessionRepository reads open sessions and message-not-received lag
// candidates and writes thread lag alert lines.
type StuckSessionRepository interface {
	ListOpenSessionsForStuckCheck(ctx context.Context) ([]ActiveSession, error)
	ListMessageNotReceivedCandidates(ctx context.Context, now time.Time, maxOnlineAge time.Duration) ([]MessageNotReceivedCandidate, error)
	PostMessageNotReceivedAlertLine(ctx context.Context, threadID, sessionID int64, body string, now time.Time) (int64, error)
}

// IncidentStore is the worker-owned incident persistence contract used by StuckSessionDetector.
type IncidentStore interface {
	CountRecentSessionIncidents(ctx context.Context, since time.Time, kinds []string) ([]domain.SessionIncidentCount, error)
	HasRecentStuckAlert(ctx context.Context, sessionID int64, reason string, since time.Time) (bool, error)
	InsertIncidents(ctx context.Context, incidents []domain.ConnectorIncident) ([]domain.ConnectorIncident, error)
}

// IncidentMetrics records Prometheus counters for connector incidents and stuck sessions.
type IncidentMetrics interface {
	IncConnectorIncident(kind, severity string)
	IncStuckSession(reason string)
}
