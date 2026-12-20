package ports

import (
	"context"

	"odea/server/internal/domain"
)

// UIBootRepository reads and persists boot/display preferences for /api/v3/ui/session and /me/display.
type UIBootRepository interface {
	HasPasskeyFactors(ctx context.Context) (bool, error)
	GetAgentDisplay(ctx context.Context, agentID int64) (*string, error)
	GetUserDisplay(ctx context.Context, userID int64) (*string, error)
	SetAgentDisplay(ctx context.Context, agentID int64, display domain.MessageDisplay) error
	SetUserDisplay(ctx context.Context, userID int64, display domain.MessageDisplay) error
}
