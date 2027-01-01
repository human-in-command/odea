package ui

import (
	"context"
	"time"
)

type UIPeopleOrgSummary struct {
	ID    int64
	Name  string
	State string
	Role  string
}

type UIPeopleMemberRow struct {
	UserID      int64
	Login       string
	DisplayName string
	Email       string
	State       string
	Role        string
	JoinedAt    time.Time
}

type UIPeopleTeamRow struct {
	ID          int64
	Name        string
	IsDefault   bool
	CreatedAt   time.Time
	ThreadCount int64
}

type UIPeopleTeamMemberRow struct {
	TeamID int64
	Login  string
}

type UIPeopleInvitationRow struct {
	ID        int64
	TeamID    *int64
	TeamName  *string
	Role      string
	Label     *string
	Email     *string
	CreatedAt time.Time
	ExpiresAt time.Time
	UsedAt    *time.Time
	RevokedAt *time.Time
	CreatedBy string
	UsedBy    *string
}

type UIPeopleFormerRow struct {
	Login       string
	DisplayName string
	Email       string
	State       string
	Elsewhere   int64
}

type UIPeopleOtherOrgRow struct {
	ID          int64
	Name        string
	State       string
	MemberCount int64
	TeamCount   int64
}

type UIPeopleRepository interface {
	ListMyPeopleOrgs(ctx context.Context, userID int64) ([]UIPeopleOrgSummary, error)
	ListOrgMembers(ctx context.Context, orgID int64) ([]UIPeopleMemberRow, error)
	ListOrgTeams(ctx context.Context, orgID int64) ([]UIPeopleTeamRow, error)
	ListOrgTeamMembers(ctx context.Context, orgID int64) ([]UIPeopleTeamMemberRow, error)
}

type UIPeopleAdminRepository interface {
	ListOrgInvitations(ctx context.Context, orgID int64) ([]UIPeopleInvitationRow, error)
	ListOrgFormerMembers(ctx context.Context, orgID int64) ([]UIPeopleFormerRow, error)
	ListAllOrgsSummary(ctx context.Context) ([]UIPeopleOtherOrgRow, error)
}
