package content

import (
	"context"

	"odea/server/internal/domain"
)

// It only rewrites a payload that is still there.
type SecretReencryptionStore interface {
	LockSecretEnvelopes(ctx context.Context, afterSecretID int64, limit int) ([]domain.StoredSecretEnvelope, error)
	// It never creates a payload.
	ReplaceSecretEnvelope(ctx context.Context, secretID int64, oldKeyID string, env domain.SecretEnvelope) (bool, error)
}
