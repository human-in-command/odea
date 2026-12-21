package orchestration

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

// ConnectorConfigRepository persists connector configuration, folders,
// inventory choices, session metrics, activity minutes, auto-successor settings,
// served welcomes, and repository end-check state.
type ConnectorConfigRepository interface {
	ListInventoryChoicesByMachine(ctx context.Context, machineID int64) ([]domain.InventoryChoice, error)
	UpsertInventoryChoice(ctx context.Context, c domain.InventoryChoice) (domain.InventoryChoice, error)
	ListMachineFolders(ctx context.Context, machineID int64, limit int) ([]string, error)
	GetSessionTokenBaseline(ctx context.Context, sessionID int64) (*domain.SessionTokenBaseline, error)
	UpsertSessionMetrics(ctx context.Context, rec domain.SessionMetricRecord) error
	UpsertActivityMinute(ctx context.Context, rec domain.ActivityMinuteRecord) error
	GetUserAutoSuccessorConfig(ctx context.Context, userID int64) (domain.UserAutoSuccessorConfig, error)
	UpsertServedWelcome(ctx context.Context, sw domain.ServedWelcome) (domain.ServedWelcome, error)
	GetSessionRepositoryInfo(ctx context.Context, sessionID int64) (domain.SessionRepositoryInfo, error)
	MarkSessionEndPrompted(ctx context.Context, sessionID int64, now time.Time) (bool, error)
	GetRepositoryEndContext(ctx context.Context, sessionID int64, authorLabel string) (domain.RepositoryEndContext, error)
}
