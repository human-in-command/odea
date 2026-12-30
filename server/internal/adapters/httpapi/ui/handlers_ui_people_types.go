package ui

import (
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

// peopleMe is the "me" block of GET /api/v3/ui/people (all keys always present).
type peopleMe struct {
	Login       string `json:"login"`
	DisplayName string `json:"display_name"`
	Email       string `json:"email"`
}

// peopleResponse is the top-level GET /api/v3/ui/people payload. Me is a
// pointer: nil when no UI profile answered, which still encodes to null.
type peopleResponse struct {
	Me            *peopleMe        `json:"me"`
	PlatformAdmin bool             `json:"platform_admin"`
	Roles         []string         `json:"roles"`
	Organizations []peopleOrgEntry `json:"organizations"`
	// Unread names the parts that could not be read. The list of codes can grow.
	Unread []apiv3.UnreadPart `json:"unread,omitempty"`
}

// peopleOrgEntry is one entry of "organizations": an organization the caller
// belongs to (peopleOrg) or, for the platform admin, one reduced to its counts
// (peopleOrgAdmin). Its unexported method closes the list to this package, so
// the generated screen types read it as the union of both.
type peopleOrgEntry interface{ isPeopleOrgEntry() }

func (peopleOrg) isPeopleOrgEntry()      {}
func (peopleOrgAdmin) isPeopleOrgEntry() {}

// peopleOrg is one organization the caller belongs to. All slices are
// always present, [] when empty.
type peopleOrg struct {
	ID          int64                    `json:"id"`
	Name        string                   `json:"name"`
	State       domain.OrganizationState `json:"state"`
	MyRole      string                   `json:"my_role"`
	CanManage   bool                     `json:"can_manage"`
	Members     []peopleMember           `json:"members"`
	Teams       []peopleTeam             `json:"teams"`
	Invitations []peopleInvitation       `json:"invitations"`
	Former      []peopleFormer           `json:"former"`
	Suspended   []peopleFormer           `json:"suspended"`
}

// peopleOrgAdmin is an organization the platform admin does not belong to,
// reduced to its counts; my_role is always null.
type peopleOrgAdmin struct {
	ID          int64   `json:"id"`
	Name        string  `json:"name"`
	State       string  `json:"state"`
	MyRole      *string `json:"my_role"`
	CanManage   bool    `json:"can_manage"`
	MemberCount int64   `json:"member_count"`
	TeamCount   int64   `json:"team_count"`
}

// peopleMember is one member row of a People organization.
type peopleMember struct {
	Login       string                 `json:"login"`
	DisplayName string                 `json:"display_name"`
	Email       string                 `json:"email"`
	State       domain.OrgAccountState `json:"state"`
	Role        string                 `json:"role"`
	Since       string                 `json:"since"`
	IsMe        bool                   `json:"is_me"`
}

// peopleTeam is one team of a People organization.
type peopleTeam struct {
	ID          int64    `json:"id"`
	Name        string   `json:"name"`
	IsDefault   bool     `json:"is_default"`
	ThreadCount int64    `json:"thread_count"`
	ContextTags []string `json:"context_tags"`
	Members     []string `json:"members"`
	CreatedAt   string   `json:"created_at"`
}

// peopleInvitation is one invitation of a People organization. used_at,
// revoked_at, created_by and used_by are null when unset (anonymized).
type peopleInvitation struct {
	ID        int64                  `json:"id"`
	TeamID    *int64                 `json:"team_id"`
	Team      string                 `json:"team"`
	Role      string                 `json:"role"`
	Label     string                 `json:"label"`
	Email     string                 `json:"email"`
	CreatedAt string                 `json:"created_at"`
	ExpiresAt string                 `json:"expires_at"`
	UsedAt    *string                `json:"used_at"`
	RevokedAt *string                `json:"revoked_at"`
	State     domain.InvitationState `json:"state"`
	CreatedBy *string                `json:"created_by"`
	UsedBy    *string                `json:"used_by"`
}

// peopleFormer is an account that arrived through an invitation of the
// organization and is no longer a member.
type peopleFormer struct {
	Login       string                 `json:"login"`
	DisplayName string                 `json:"display_name"`
	Email       string                 `json:"email"`
	State       domain.OrgAccountState `json:"state"`
	Elsewhere   bool                   `json:"elsewhere"`
}
