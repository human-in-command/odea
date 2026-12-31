package launch

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

type ConnectorConfigRepository interface {
	ListInventoryChoicesByMachine(ctx context.Context, machineID int64) ([]domain.InventoryChoice, error)
	GetSessionRepositoryInfo(ctx context.Context, sessionID int64) (domain.SessionRepositoryInfo, error)
	MarkSessionEndPrompted(ctx context.Context, sessionID int64, now time.Time) (bool, error)
	GetRepositoryEndContext(ctx context.Context, sessionID int64, authorLabel string) (domain.RepositoryEndContext, error)
}
