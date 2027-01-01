package worker

import (
	"context"
	"time"
)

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

type GatewayRepository interface {
	ListGatewaysToWatch(ctx context.Context, horizon, since time.Time) ([]GatewayRow, error)
	GatewayNoticeAlreadyPosted(ctx context.Context, threadID, gatewayID int64, stage string, deadline time.Time) (bool, error)
}

type SecretRepository interface {
	ListPendingSecrets(ctx context.Context) ([]SecretCandidate, error)
	EraseSecret(ctx context.Context, secretID int64, reason string, now time.Time) (bool, error)
}
