package orchestration

import (
	"context"

	"odea/server/internal/domain"
)

// InstallationRepository persists machine tool installations and SemVer
// compatibility metadata.
type InstallationRepository interface {
	UpsertInstallation(ctx context.Context, inst domain.Installation) (domain.Installation, error)
	ListInstallationsByMachine(ctx context.Context, machineID int64) ([]domain.Installation, error)
	ListInstallationsByOwner(ctx context.Context, ownerUserID int64) ([]domain.Installation, error)
	FindInstallationByMachineAndTool(ctx context.Context, machineID int64, tool string) (domain.Installation, error)
}

// InstallationAccountsRepository manages N:M bindings between machine tool
// installations and tool accounts (installation_accounts).
type InstallationAccountsRepository interface {
	UpsertInstallationAccount(ctx context.Context, ia domain.InstallationAccount) error
	SyncInstallationAccounts(ctx context.Context, installationID int64, accounts []domain.InstallationAccount) error
	ListInstallationAccountsByInstallationIDs(ctx context.Context, installationIDs []int64) (map[int64][]domain.InstallationAccount, error)
}
