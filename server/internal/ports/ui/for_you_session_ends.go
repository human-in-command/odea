package ui

import (
	"context"
	"time"
)

type UIForYouSessionEndRow struct {
	RequestID       int64
	RequestState    string
	Reason          string
	RequestedAt     time.Time
	SessionID       int64
	SessionCode     string
	SessionRole     *string
	Adapter         string
	AgentType       string
	Repo            string
	Machine         string
	LastSeenAt      *time.Time
	RequesterHandle string
	ConnectorStep   string
}

type UIForYouSessionEndRepository interface {
	ListForYouSessionEnds(ctx context.Context, ownerUserID int64) ([]UIForYouSessionEndRow, error)
}
