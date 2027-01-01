package ui

import (
	"context"
	"errors"
	"time"
)

var (
	ErrAlreadyOrganizationMember = errors.New("already organization member")
	// ErrInvitationAlreadyUsed is returned when an invitation is concurrently marked used before update.
	ErrInvitationAlreadyUsed = errors.New("invitation already used")
)

type InvitationPreviewRow struct {
	OrganizationName  string
	OrganizationState string
	Role              string
	Email             *string
	ExpiresAt         time.Time
	UsedAt            *time.Time
	RevokedAt         *time.Time
}

type InvitationStatusRow struct {
	OrganizationState string
	ExpiresAt         time.Time
	UsedAt            *time.Time
	RevokedAt         *time.Time
}

type LockedInvitationRow struct {
	ID                int64
	OrganizationID    int64
	OrganizationName  string
	OrganizationState string
	TeamID            *int64
	Role              string
	Email             *string
	ExpiresAt         time.Time
	UsedAt            *time.Time
	RevokedAt         *time.Time
}

type ExistingUserIdentity struct {
	Login       string
	DisplayName string
	Email       string
}

type ResolvedInvitationNewUser struct {
	Login          string
	DisplayName    string
	Email          string
	CodeFactorHash []byte
}

type InvitationSessionParams struct {
	TokenHash string
	ExpiresAt time.Time
	ClientIP  string
	Origin    string
	Browser   string
}

type AcceptInvitationTxParams struct {
	CodeHash      string
	Now           time.Time
	AsCurrentUser bool
	CurrentUserID int64
	Session       *InvitationSessionParams
}

type AcceptInvitationTxResult struct {
	UserID           int64
	Login            string
	DisplayName      string
	Email            string
	NewUser          bool
	OrganizationID   int64
	OrganizationName string
	Role             string
}

type UIInvitationsRepository interface {
	GetInvitationPreviewByHash(ctx context.Context, codeHash string) (InvitationPreviewRow, error)
	ListUserDisplayNames(ctx context.Context) ([]string, error)
	GetInvitationStatusByHash(ctx context.Context, codeHash string) (InvitationStatusRow, error)
	AcceptInvitationTx(
		ctx context.Context,
		p AcceptInvitationTxParams,
		checkUsable func(inv LockedInvitationRow) error,
		resolveNewUser func(inv LockedInvitationRow, checkEmailTaken func(string) (bool, error), loadExisting func() ([]ExistingUserIdentity, error)) (ResolvedInvitationNewUser, error),
	) (AcceptInvitationTxResult, error)
}
