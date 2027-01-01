package toolaccounts

import (
	"context"

	"odea/server/internal/domain"
)

type OwnerToolAccountData struct {
	Accounts      []domain.ToolAccount
	Quotas        []domain.QuotaWindow
	Installations []domain.Installation
}

// One consolidated read for the model selection overview, see #1435.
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
