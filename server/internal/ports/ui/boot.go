package ui

import (
	"context"

	"odea/server/internal/domain"
)

type UIBootRepository interface {
	HasPasskeyFactors(ctx context.Context) (bool, error)
	GetAgentDisplay(ctx context.Context, agentID int64) (*string, error)
	GetUserDisplay(ctx context.Context, userID int64) (*string, error)
	SetAgentDisplay(ctx context.Context, agentID int64, display domain.MessageDisplay) error
	SetUserDisplay(ctx context.Context, userID int64, display domain.MessageDisplay) error
}
