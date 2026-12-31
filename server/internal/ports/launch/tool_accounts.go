package launch

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

type ToolAccountRepository interface {
	UpsertToolAccount(ctx context.Context, acc domain.ToolAccount) (domain.ToolAccount, error)
	// Single trial of a paused account, held until a moment: false when another launch holds it.
	ClaimAccountTrial(ctx context.Context, accountID int64, quota string, now, until time.Time) (bool, error)
	ListToolAccountsByOwner(ctx context.Context, ownerUserID int64) ([]domain.ToolAccount, error)
	GetToolAccountByOwnerAndProvider(ctx context.Context, ownerUserID int64, provider string) (domain.ToolAccount, error)
}

type ToolConnectionRepository interface {
	GetMachineOwnership(ctx context.Context, machineID int64) (ownerUserID int64, retired bool, err error)
}
