package worker

import (
	"context"
	"time"
)

// GatewayRow holds a non-revoked gateway candidate for warning or expiry.
type GatewayRow struct {
	ID            int64
	ThreadID      int64
	Name          string
	AgentID       int64
	CreatedAt     time.Time
	ExpiresAt     time.Time
	ActivatedAt   *time.Time
	ThreadState   string
	ThreadOwnerID *int64
	ThreadTeamID  *int64
}

// SecretCandidate holds a pending secret with recipient completion state.
type SecretCandidate struct {
	ID             int64
	MessageID      int64
	ThreadID       int64
	ExpiresAt      time.Time
	MessageDeleted bool
	TotalCount     int
	ReceivedCount  int
	OpenPending    int
}

// GatewayRepository queries external guest gateways due for warnings or expiry.
type GatewayRepository interface {
	ListGatewaysToWatch(ctx context.Context, horizon, since time.Time) ([]GatewayRow, error)
	GatewayNoticeAlreadyPosted(ctx context.Context, threadID, gatewayID int64, stage string, deadline time.Time) (bool, error)
}

// SecretRepository queries and erases expired or completed secret plaintexts.
type SecretRepository interface {
	ListPendingSecrets(ctx context.Context) ([]SecretCandidate, error)
	EraseSecret(ctx context.Context, secretID int64, reason string, now time.Time) (bool, error)
}
