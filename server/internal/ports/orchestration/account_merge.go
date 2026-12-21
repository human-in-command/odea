package orchestration

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

// MergeDefaultAccountParams folds the default account of a provider into the
// identified account.
type MergeDefaultAccountParams struct {
	OwnerUserID int64
	GhostID     int64
	GhostKey    string
	TargetID    int64
	Now         time.Time
}

// AccountMergeRepository folds a default tool account into an identified account.
// Its methods run in the caller's transaction.
type AccountMergeRepository interface {
	// ListAccountMergeFacts lists the owner's accounts of a provider with
	// whether a live machine's installation still carries them.
	ListAccountMergeFacts(ctx context.Context, ownerUserID int64, provider string) ([]domain.AccountMergeFacts, error)
	// GetToolAccountByID reads a tool account (marks are not loaded).
	GetToolAccountByID(ctx context.Context, id int64) (domain.ToolAccount, error)
	// MergeDefaultAccount moves references pointing at the ghost (sessions,
	// actions, installations, quota history and live quotas, marks, settings)
	// to the target, records the automatic alias and deletes the empty ghost.
	// It returns the ghost marks set aside because the target's mark won.
	MergeDefaultAccount(ctx context.Context, p MergeDefaultAccountParams) (discarded []domain.AccountChoice, err error)
}
