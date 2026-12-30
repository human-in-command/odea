package content

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

// SecretRepository persists AEAD-encrypted agent secrets and shared erasure.
type SecretRepository interface {
	CreateSecret(ctx context.Context, rec domain.SecretRecord, env domain.SecretEnvelope, recipientSessionIDs []int64) (domain.SecretRecord, error)
	GetSecretForRecipient(ctx context.Context, threadID, secretID, sessionID int64) (domain.SecretRecord, domain.SecretEnvelope, *time.Time, error)
	MarkSecretReceived(ctx context.Context, secretID, sessionID int64, now time.Time) (domain.SecretReceipt, error)
	EraseSecret(ctx context.Context, secretID int64, reason string, now time.Time) error
}

type SecretShareRepository interface {
	GetSecretShareParty(ctx context.Context, threadID, sessionID int64) (domain.SecretShareParty, error)
}

// HumanSecretRepository persists AEAD-encrypted secrets addressed to human operators.
type HumanSecretRepository interface {
	CreateHumanSecret(ctx context.Context, rec domain.SecretRecord, env domain.SecretEnvelope) (domain.SecretRecord, error)
	ListHumanSecrets(ctx context.Context, threadID int64, now time.Time, limit int) ([]domain.HumanSecretMeta, error)
	GetHumanSecretForUpdate(ctx context.Context, threadID, secretID int64) (domain.SecretRecord, domain.SecretEnvelope, error)
	ConsumeHumanSecret(ctx context.Context, secretID, userID int64, now time.Time) error
	DestroyHumanSecret(ctx context.Context, secretID, userID int64, now time.Time) error
}
