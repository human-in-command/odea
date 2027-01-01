package toolaccounts

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

type MergeDefaultAccountParams struct {
	OwnerUserID int64
	GhostID     int64
	GhostKey    string
	TargetID    int64
	Now         time.Time
}

// Its methods run in the caller's transaction.
type AccountMergeRepository interface {
	ListAccountMergeFacts(ctx context.Context, ownerUserID int64, provider string) ([]domain.AccountMergeFacts, error)
	// The marks are not loaded.
	GetToolAccountByID(ctx context.Context, id int64) (domain.ToolAccount, error)
	// discarded holds the ghost marks set aside because the target's mark won.
	MergeDefaultAccount(ctx context.Context, p MergeDefaultAccountParams) (discarded []domain.AccountChoice, err error)
}
