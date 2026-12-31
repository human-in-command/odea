package ui

import (
	"context"

	"odea/server/internal/domain"
)

type ToolAccountCredentialRepository interface {
	CreateManagedToolAccount(ctx context.Context, acc domain.ToolAccount, write domain.ToolAccountCredentialWrite) (domain.ManagedCredentialStatus, error)
	StoreToolAccountCredential(ctx context.Context, accountID int64, write domain.ToolAccountCredentialWrite) (domain.ManagedCredentialStatus, error)
	RemoveToolAccountCredential(ctx context.Context, accountID int64, write domain.ToolAccountCredentialWrite) (domain.ManagedCredentialStatus, error)
}
