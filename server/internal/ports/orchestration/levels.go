package orchestration

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

// LevelChoiceKey identifies a per-level model choice (#838) for reset ("restore
// Odea's default"): tool, provider ("" wildcard), quota ("" the whole provider)
// and level rank.
type LevelChoiceKey struct {
	Tool     string
	Provider string
	QuotaKey string
	Rank     int
}

// LevelOverrideRepository provides persistence for per-user cognitive tier
// overrides (user_level_overrides).
type LevelOverrideRepository interface {
	ListUserLevelOverrides(ctx context.Context, ownerUserID int64) ([]domain.UserLevelOverride, error)
	ListUserLevelOverridesByOwners(ctx context.Context, ownerUserIDs []int64) (map[int64][]domain.UserLevelOverride, error)
	UpsertUserLevelOverrides(ctx context.Context, ownerUserID int64, overrides []domain.UserLevelOverride, resetKeys [][3]string, now time.Time) error
}

// OrchestrationLevelRepository provides persistence for per-level model choices
// (user_level_model_choices, #838) and automatic arbitration audit entries
// (arbitration_audit_log).
type OrchestrationLevelRepository interface {
	ListUserLevelModelChoices(ctx context.Context, ownerUserID int64) ([]domain.LevelModelChoice, error)
	ListUserLevelModelChoicesByOwners(ctx context.Context, ownerUserIDs []int64) (map[int64][]domain.LevelModelChoice, error)
	UpsertUserLevelModelChoices(ctx context.Context, ownerUserID int64, choices []domain.LevelModelChoice, resetKeys []LevelChoiceKey, now time.Time) error
	RecordArbitrationDecision(ctx context.Context, entry domain.ArbitrationAuditEntry) error
}

// LevelsPanelRepository reads what the levels panel of the web interface shows
// beside the arbitration itself: past quota measures, latest launches and
// handoffs, and open sessions.
type LevelsPanelRepository interface {
	ListQuotaHistorySince(ctx context.Context, ownerUserID int64, since time.Time) ([]domain.QuotaWindow, error)
	ListRecentLaunches(ctx context.Context, ownerUserID int64, limit int) ([]domain.LevelsPanelLaunch, error)
	ListRecentHandoffs(ctx context.Context, ownerUserID int64, limit int) ([]domain.LevelsPanelHandoff, error)
	ListOpenSessionModels(ctx context.Context, ownerUserID int64) ([]domain.LevelsPanelSession, error)
	ListHiddenNewerModels(ctx context.Context, ownerUserID int64) ([]domain.HiddenNewerModel, error)
	HideNewerModel(ctx context.Context, ownerUserID int64, hidden domain.HiddenNewerModel, now time.Time) error
}
