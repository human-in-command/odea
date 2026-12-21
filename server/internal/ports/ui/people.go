package ui

import (
	"context"
	"time"
)

// UIPeopleOrgSummary holds one organization the caller belongs to.
type UIPeopleOrgSummary struct {
	ID    int64
	Name  string
	State string
	Role  string
}

// UIPeopleMemberRow holds one organization membership row.
type UIPeopleMemberRow struct {
	UserID      int64
	Login       string
	DisplayName string
	Email       string
	State       string
	Role        string
	JoinedAt    time.Time
}

// UIPeopleTeamRow holds one organization team summary row.
type UIPeopleTeamRow struct {
	ID          int64
	Name        string
	IsDefault   bool
	CreatedAt   time.Time
	ThreadCount int64
}

// UIPeopleTeamMemberRow links a team ID to a member login.
type UIPeopleTeamMemberRow struct {
	TeamID int64
	Login  string
}

// UIPeopleInvitationRow holds one organization invitation row.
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

// UIPeopleFormerRow holds a former member invited by an organization.
type UIPeopleFormerRow struct {
	Login       string
	DisplayName string
	Email       string
	State       string
	Elsewhere   int64
}

// UIPeopleOtherOrgRow holds an organization summary for platform admins.
type UIPeopleOtherOrgRow struct {
	ID          int64
	Name        string
	State       string
	MemberCount int64
	TeamCount   int64
}

// UIPeopleRepository loads organizations, members, and teams for GET /api/v3/ui/people.
type UIPeopleRepository interface {
	ListMyPeopleOrgs(ctx context.Context, userID int64) ([]UIPeopleOrgSummary, error)
	ListOrgMembers(ctx context.Context, orgID int64) ([]UIPeopleMemberRow, error)
	ListOrgTeams(ctx context.Context, orgID int64) ([]UIPeopleTeamRow, error)
	ListOrgTeamMembers(ctx context.Context, orgID int64) ([]UIPeopleTeamMemberRow, error)
}

// UIPeopleAdminRepository loads manager-only invitations, former accounts, and admin org summaries.
type UIPeopleAdminRepository interface {
	ListOrgInvitations(ctx context.Context, orgID int64) ([]UIPeopleInvitationRow, error)
	ListOrgFormerMembers(ctx context.Context, orgID int64) ([]UIPeopleFormerRow, error)
	ListAllOrgsSummary(ctx context.Context) ([]UIPeopleOtherOrgRow, error)
}
