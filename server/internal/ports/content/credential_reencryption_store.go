package content

import (
	"context"

	"odea/server/internal/domain"
)

type CredentialReencryptionStore interface {
	LockToolAccountCredentials(ctx context.Context, afterAccountID int64, limit int) ([]domain.StoredToolAccountCredential, error)
	ReplaceToolAccountCredential(ctx context.Context, accountID int64, oldKeyID string, env domain.SecretEnvelope) (bool, error)
}
