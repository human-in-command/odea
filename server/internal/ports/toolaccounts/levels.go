package toolaccounts

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

// Per-level model choice (#838); an empty provider is a wildcard, and an empty quota means the whole provider.
type LevelChoiceKey struct {
	Tool     string
	Provider string
	QuotaKey string
	Rank     int
}

type LevelOverrideRepository interface {
	ListUserLevelOverrides(ctx context.Context, ownerUserID int64) ([]domain.UserLevelOverride, error)
	ListUserLevelOverridesByOwners(ctx context.Context, ownerUserIDs []int64) (map[int64][]domain.UserLevelOverride, error)
	DeleteUserLevelOverrides(ctx context.Context, ownerUserID int64, keys [][3]string) error
}

type OrchestrationLevelRepository interface {
	ListUserLevelModelChoices(ctx context.Context, ownerUserID int64) ([]domain.LevelModelChoice, error)
	ListUserLevelModelChoicesByOwners(ctx context.Context, ownerUserIDs []int64) (map[int64][]domain.LevelModelChoice, error)
	UpsertUserLevelModelChoices(ctx context.Context, ownerUserID int64, choices []domain.LevelModelChoice, resetKeys []LevelChoiceKey, now time.Time) error
	RecordArbitrationDecision(ctx context.Context, entry domain.ArbitrationAuditEntry) error
}
