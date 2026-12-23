package content

import (
	"context"

	"odea/server/internal/domain"
)

// SecretReencryptionStore walks the stored encrypted payloads to replace their
// key. It only ever rewrites a payload that is still there.
type SecretReencryptionStore interface {
	// LockSecretEnvelopes returns, in id order, up to limit payloads whose
	// secret id is above afterSecretID, locked for the current transaction.
	LockSecretEnvelopes(ctx context.Context, afterSecretID int64, limit int) ([]domain.StoredSecretEnvelope, error)
	// ReplaceSecretEnvelope writes env over the payload of secretID if it still
	// exists under oldKeyID, and reports whether it did. It never creates one.
	ReplaceSecretEnvelope(ctx context.Context, secretID int64, oldKeyID string, env domain.SecretEnvelope) (bool, error)
}
