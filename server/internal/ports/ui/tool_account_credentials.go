package ui

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

// ToolAccountCredentialWrite never holds the key: Seal closes over it and returns its
// encrypted form once the account is known (#3296).
type ToolAccountCredentialWrite struct {
	OwnerUserID int64
	DecidedAt   time.Time
	Seal        func(acc domain.ToolAccount) (domain.SealedToolAccountCredential, error)
}

type ToolAccountCredentialRepository interface {
	CreateManagedToolAccount(ctx context.Context, acc domain.ToolAccount, write ToolAccountCredentialWrite) (domain.ManagedCredentialStatus, error)
	StoreToolAccountCredential(ctx context.Context, accountID int64, write ToolAccountCredentialWrite) (domain.ManagedCredentialStatus, error)
	RemoveToolAccountCredential(ctx context.Context, accountID int64, write ToolAccountCredentialWrite) (domain.ManagedCredentialStatus, error)
}
