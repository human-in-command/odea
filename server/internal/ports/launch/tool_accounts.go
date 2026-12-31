package launch

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

// ToolAccountRepository persists tool accounts and consolidated owner reads.
type ToolAccountRepository interface {
	UpsertToolAccount(ctx context.Context, acc domain.ToolAccount) (domain.ToolAccount, error)
	// ClaimAccountTrial takes the single trial of a paused account (domain/free_trial.go)
	// until a moment: false when another launch holds it.
	ClaimAccountTrial(ctx context.Context, accountID int64, quota string, now, until time.Time) (bool, error)
	ListToolAccountsByOwner(ctx context.Context, ownerUserID int64) ([]domain.ToolAccount, error)
	GetToolAccountByOwnerAndProvider(ctx context.Context, ownerUserID int64, provider string) (domain.ToolAccount, error)
}

// ToolConnectionRepository persists tool connections and machine ownership lookups.
type ToolConnectionRepository interface {
	GetMachineOwnership(ctx context.Context, machineID int64) (ownerUserID int64, retired bool, err error)
}
