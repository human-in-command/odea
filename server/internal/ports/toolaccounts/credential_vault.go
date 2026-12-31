package toolaccounts

import (
	"context"

	"odea/server/internal/domain"
)

type CredentialVault interface {
	StoreToolAccountCredential(ctx context.Context, accountID int64, write domain.ToolAccountCredentialWrite) (domain.ManagedCredentialStatus, error)
}
