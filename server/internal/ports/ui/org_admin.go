package ui

import (
	"context"
	"errors"
	"time"
)

var (
	ErrOrgNameTaken  = errors.New("organization name already taken")
	ErrTeamNameTaken = errors.New("team name already taken")
	ErrTeamNotEmpty  = errors.New("team not empty")
)

type UIOrgRights struct {
	PlatformAdmin bool
	Role          string
	OrgExists     bool
	OrgName       string
	OrgState      string
}

type CreateOrganizationTxParams struct {
	ActorUserID     int64
	Name            string
	DefaultTeamName string
	Now             time.Time
}

type CreateOrganizationTxResult struct {
	OrgID         int64
	DefaultTeamID int64
}

type RenameOrganizationTxParams struct {
	ActorUserID int64
	OrgID       int64
	OldName     string
	NewName     string
	Now         time.Time
}

type CreateInvitationTxParams struct {
	ActorUserID int64
	OrgID       int64
	TeamID      *int64
	Role        string
	Label       *string
	Email       *string
	CodeHash    string
	Now         time.Time
	ExpiresAt   time.Time
}

type RevokeInvitationRow struct {
	ExpiresAt time.Time
	UsedAt    *time.Time
	RevokedAt *time.Time
}

type CreateTeamTxParams struct {
	ActorUserID int64
	OrgID       int64
	Name        string
	Now         time.Time
}

type UITeamSummary struct {
	ID             int64
	OrganizationID int64
	Name           string
}

type DeleteTeamTxResult struct {
	NotFound    bool
	ThreadCount int64
}

type UIOrgAdminRepository interface {
	GetOrgRights(ctx context.Context, userID, orgID int64) (UIOrgRights, error)
	IsUserPlatformAdmin(ctx context.Context, userID int64) (bool, error)
	CreateOrganizationTx(ctx context.Context, p CreateOrganizationTxParams) (CreateOrganizationTxResult, error)
	RenameOrganizationTx(ctx context.Context, p RenameOrganizationTxParams) error
}

type UIOrgInvitationsAdminRepository interface {
	TeamBelongsToOrg(ctx context.Context, teamID, orgID int64) (bool, error)
	CreateInvitationTx(ctx context.Context, p CreateInvitationTxParams) (int64, error)
	RevokeInvitationTx(ctx context.Context, orgID, invID, actorUserID int64, now time.Time, checkAllowed func(RevokeInvitationRow) error) error
}

type UIOrgTeamsAdminRepository interface {
	CreateTeamTx(ctx context.Context, p CreateTeamTxParams) (int64, error)
	GetTeamSummary(ctx context.Context, teamID int64) (UITeamSummary, error)
	DeleteTeamTx(ctx context.Context, teamID, orgID, actorUserID int64, teamName string, now time.Time) (DeleteTeamTxResult, error)
}
