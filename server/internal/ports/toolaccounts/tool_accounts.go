package toolaccounts

import (
	"context"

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

type ToolAccountRepository interface {
	UpsertToolAccount(ctx context.Context, acc domain.ToolAccount) (domain.ToolAccount, error)
	ListToolAccountsByOwner(ctx context.Context, ownerUserID int64) ([]domain.ToolAccount, error)
	LoadOwnerToolAccountData(ctx context.Context, ownerUserID int64) (OwnerToolAccountData, error)
	LoadOwnerModelSelectionData(ctx context.Context, ownerUserID int64) (OwnerModelSelectionData, error)
}
