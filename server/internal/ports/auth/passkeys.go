package auth

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

type PasskeyLoginFactor struct {
	FactorID int64
	RawData  []byte
	User     domain.User
}

type AuthFactorAlertParams struct {
	UserID  int64
	At      time.Time
	Action  domain.AuthFactorAction
	Kind    domain.AuthFactorKind
	Label   *string
	IP      string
	Origin  string
	Browser string
}

type Passkeys interface {
	GetPasskeyFactorByCredentialID(ctx context.Context, credentialID string) (PasskeyLoginFactor, error)
	UpdatePasskeyFactorUsage(ctx context.Context, factorID int64, data []byte, lastUsedAt time.Time) error
	InsertPasskeyFactor(ctx context.Context, userID int64, data []byte, label, credentialID string, createdAt time.Time) (int64, error)
	RenamePasskeyFactor(ctx context.Context, factorID, userID int64, label string) (bool, error)
	DeletePasskeyFactor(ctx context.Context, factorID, userID int64) (*string, error)
}

type PasskeySecurity interface {
	GetUserPasskeyIdentity(ctx context.Context, userID int64) (email, displayName string, err error)
	ListUserPasskeyCredentialIDs(ctx context.Context, userID int64) ([]string, error)
	CountUserAuthFactors(ctx context.Context, userID int64) (int64, error)
	InsertAuthFactorAlert(ctx context.Context, p AuthFactorAlertParams) error
	MarkAuthFactorAlertSeen(ctx context.Context, alertID, userID int64, seenAt time.Time) (bool, error)
}
