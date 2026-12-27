package orchestration

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

// OwnerToolAccountData bundles an owner's tool accounts, quota windows, and
// active machine installations (with installation accounts and shared
// subscription models applied) from a consolidated read.
type OwnerToolAccountData struct {
	Accounts      []domain.ToolAccount
	Quotas        []domain.QuotaWindow
	Installations []domain.Installation
}

// OwnerModelSelectionData is OwnerToolAccountData plus the other reads of the
// model selection overview, from one consolidated read (#1435).
type OwnerModelSelectionData struct {
	OwnerToolAccountData
	AutoSwitchOnUnavailable bool
	LevelOverrides          []domain.UserLevelOverride
	LevelChoices            []domain.LevelModelChoice
	LastLaunches            []domain.ProviderLastLaunch
}

// ToolAccountRepository persists tool accounts and consolidated owner reads.
type ToolAccountRepository interface {
	UpsertToolAccount(ctx context.Context, acc domain.ToolAccount) (domain.ToolAccount, error)
	// ClaimAccountTrial takes the single trial of a free account (domain/free_trial.go)
	// until a moment: false when another launch holds it.
	ClaimAccountTrial(ctx context.Context, accountID int64, quota string, now, until time.Time) (bool, error)
	ListToolAccountsByOwner(ctx context.Context, ownerUserID int64) ([]domain.ToolAccount, error)
	LoadOwnerToolAccountData(ctx context.Context, ownerUserID int64) (OwnerToolAccountData, error)
	LoadOwnerModelSelectionData(ctx context.Context, ownerUserID int64) (OwnerModelSelectionData, error)
	GetToolAccountByOwnerAndProvider(ctx context.Context, ownerUserID int64, provider string) (domain.ToolAccount, error)
}

// QuotaArbitrationRepository persists quota windows and arbitration
// session/preference reads.
type QuotaArbitrationRepository interface {
	UpsertQuota(ctx context.Context, ownerUserID int64, q domain.QuotaWindow) (domain.QuotaWindow, error)
	ListQuotasByOwner(ctx context.Context, ownerUserID int64) ([]domain.QuotaWindow, error)
	ListOpenSessionsForArbitration(ctx context.Context, ownerUserID int64) ([]domain.ArbitrationSession, error)
	GetUserAutoSwitchOnUnavailable(ctx context.Context, userID int64) (bool, error)
	ListProviderLastLaunches(ctx context.Context, ownerUserID int64) ([]domain.ProviderLastLaunch, error)
}
