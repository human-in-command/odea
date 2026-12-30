package ui

import (
	"context"
	"time"

	"odea/server/internal/domain"
	uiports "odea/server/internal/ports/ui"
	"odea/shared/apiv3"
)

type UIPeopleMember struct {
	Login       string
	DisplayName string
	Email       string
	State       string
	Role        string
	Since       time.Time
	IsMe        bool
}

type UIPeopleTeam struct {
	ID          int64
	Name        string
	IsDefault   bool
	ThreadCount int64
	ContextTags []string
	Members     []string
	CreatedAt   time.Time
}

type UIPeopleInvitation struct {
	ID        int64
	TeamID    *int64
	Team      *string
	Role      string
	Label     *string
	Email     *string
	CreatedAt time.Time
	ExpiresAt time.Time
	UsedAt    *time.Time
	RevokedAt *time.Time
	State     string
	CreatedBy *string
	UsedBy    *string
}

type UIPeopleFormer struct {
	Login       string
	DisplayName string
	Email       string
	State       string
	Elsewhere   bool
}

type UIPeopleOrgEntry struct {
	IsOwnSummary bool
	ID           int64
	Name         string
	State        string
	MyRole       string
	CanManage    bool
	Members      []UIPeopleMember
	Teams        []UIPeopleTeam
	Invitations  []UIPeopleInvitation
	Former       []UIPeopleFormer
	Suspended    []UIPeopleFormer
	MemberCount  int64
	TeamCount    int64
}

func peopleInvitationState(revokedAt, usedAt *time.Time, expiresAt, now time.Time) string {
	switch {
	case revokedAt != nil:
		return "revoked"
	case usedAt != nil:
		return "used"
	case !expiresAt.After(now):
		return "expired"
	default:
		return "pending"
	}
}

func (s *Service) buildPeopleTeams(ctx context.Context, orgID int64) ([]UIPeopleTeam, error) {
	teamRows, err := s.stores.People.ListOrgTeams(ctx, orgID)
	if err != nil {
		return nil, err
	}
	teams := make([]UIPeopleTeam, 0, len(teamRows))
	teamIdx := make(map[int64]int, len(teamRows))
	teamIDs := make([]int64, 0, len(teamRows))
	for _, tr := range teamRows {
		teamIdx[tr.ID] = len(teams)
		teamIDs = append(teamIDs, tr.ID)
		teams = append(teams, UIPeopleTeam{
			ID:          tr.ID,
			Name:        tr.Name,
			IsDefault:   tr.IsDefault,
			ThreadCount: tr.ThreadCount,
			ContextTags: []string{},
			Members:     make([]string, 0),
			CreatedAt:   tr.CreatedAt,
		})
	}
	teamTags, err := s.stores.TeamContexts.TeamContextTagsByIDs(ctx, teamIDs)
	if err != nil {
		return nil, err
	}
	for tid, idx := range teamIdx {
		if tags := teamTags[tid]; tags != nil {
			teams[idx].ContextTags = tags
		}
	}
	memberRows, err := s.stores.People.ListOrgTeamMembers(ctx, orgID)
	if err != nil {
		return nil, err
	}
	for _, mr := range memberRows {
		if idx, ok := teamIdx[mr.TeamID]; ok {
			teams[idx].Members = append(teams[idx].Members, mr.Login)
		}
	}
	return teams, nil
}

func (s *Service) buildPeopleOrgInvitations(ctx context.Context, orgID int64, logins map[string]struct{}, now time.Time) ([]UIPeopleInvitation, []UIPeopleFormer, []UIPeopleFormer, error) {
	invRows, err := s.stores.PeopleAdmin.ListOrgInvitations(ctx, orgID)
	if err != nil {
		return nil, nil, nil, err
	}
	invitations := make([]UIPeopleInvitation, 0, len(invRows))
	for _, ir := range invRows {
		var usedBy string
		if ir.UsedBy != nil {
			usedBy = *ir.UsedBy
		}
		var createdByOut, usedByOut *string
		if _, ok := logins[ir.CreatedBy]; ok {
			cb := ir.CreatedBy
			createdByOut = &cb
		}
		if _, ok := logins[usedBy]; ok && usedBy != "" {
			ub := usedBy
			usedByOut = &ub
		}
		invitations = append(invitations, UIPeopleInvitation{
			ID:        ir.ID,
			TeamID:    ir.TeamID,
			Team:      ir.TeamName,
			Role:      ir.Role,
			Label:     ir.Label,
			Email:     ir.Email,
			CreatedAt: ir.CreatedAt,
			ExpiresAt: ir.ExpiresAt,
			UsedAt:    ir.UsedAt,
			RevokedAt: ir.RevokedAt,
			State:     peopleInvitationState(ir.RevokedAt, ir.UsedAt, ir.ExpiresAt, now),
			CreatedBy: createdByOut,
			UsedBy:    usedByOut,
		})
	}

	formerRows, err := s.stores.PeopleAdmin.ListOrgFormerMembers(ctx, orgID)
	if err != nil {
		return nil, nil, nil, err
	}
	former := make([]UIPeopleFormer, 0, len(formerRows))
	suspended := make([]UIPeopleFormer, 0)
	for _, fr := range formerRows {
		item := UIPeopleFormer{
			Login:       fr.Login,
			DisplayName: fr.DisplayName,
			Email:       fr.Email,
			State:       fr.State,
			Elsewhere:   fr.Elsewhere > 0,
		}
		former = append(former, item)
		if fr.State == "suspended" {
			suspended = append(suspended, item)
		}
	}
	return invitations, former, suspended, nil
}

func (s *Service) buildPeopleOrg(ctx context.Context, o uiports.UIPeopleOrgSummary, userID int64, manager bool, now time.Time) (UIPeopleOrgEntry, error) {
	memberRows, err := s.stores.People.ListOrgMembers(ctx, o.ID)
	if err != nil {
		return UIPeopleOrgEntry{}, err
	}
	members := make([]UIPeopleMember, 0, len(memberRows))
	logins := make(map[string]struct{}, len(memberRows))
	for _, mr := range memberRows {
		logins[mr.Login] = struct{}{}
		members = append(members, UIPeopleMember{
			Login:       mr.Login,
			DisplayName: mr.DisplayName,
			Email:       mr.Email,
			State:       mr.State,
			Role:        mr.Role,
			Since:       mr.JoinedAt,
			IsMe:        mr.UserID == userID,
		})
	}
	teams, err := s.buildPeopleTeams(ctx, o.ID)
	if err != nil {
		return UIPeopleOrgEntry{}, err
	}
	invitations := make([]UIPeopleInvitation, 0)
	former := make([]UIPeopleFormer, 0)
	suspended := make([]UIPeopleFormer, 0)
	if manager {
		invitations, former, suspended, err = s.buildPeopleOrgInvitations(ctx, o.ID, logins, now)
		if err != nil {
			return UIPeopleOrgEntry{}, err
		}
	}
	return UIPeopleOrgEntry{
		ID:          o.ID,
		Name:        o.Name,
		State:       o.State,
		MyRole:      o.Role,
		CanManage:   manager,
		Members:     members,
		Teams:       teams,
		Invitations: invitations,
		Former:      former,
		Suspended:   suspended,
	}, nil
}

// GetAdministeredOrganization answers the platform admin, whose MyRole there is the authority they act with.
func (s *Service) GetAdministeredOrganization(ctx context.Context, actor domain.Actor, orgID int64) (UIPeopleOrgEntry, error) {
	userID, isAdmin, err := requireUIActor(actor)
	if err != nil {
		return UIPeopleOrgEntry{}, err
	}
	if !isAdmin {
		return UIPeopleOrgEntry{}, domain.Forbidden(
			apiv3.CodeNotPlatformAdmin,
			"Only the platform admin can administer any organization.",
			"Ask a platform administrator.",
		)
	}
	rights, err := s.stores.OrgAdmin.GetOrgRights(ctx, userID, orgID)
	if err != nil {
		return UIPeopleOrgEntry{}, err
	}
	if !rights.OrgExists {
		return UIPeopleOrgEntry{}, errUnknownOrg()
	}
	authority := domain.OrgStanding{Membership: domain.OrgRole(rights.Role), PlatformAdmin: true}.Authority()
	summary := uiports.UIPeopleOrgSummary{ID: orgID, Name: rights.OrgName, State: rights.OrgState, Role: string(authority)}
	return s.buildPeopleOrg(ctx, summary, userID, authority.Manages(), s.clock.Now().UTC())
}

func (s *Service) ListPeopleOrganizations(ctx context.Context, actor domain.Actor) ([]UIPeopleOrgEntry, error) {
	userID, isAdmin, err := requireUIActor(actor)
	if err != nil {
		return nil, err
	}
	mine, err := s.stores.People.ListMyPeopleOrgs(ctx, userID)
	if err != nil {
		return nil, err
	}
	now := s.clock.Now().UTC()
	orgs := make([]UIPeopleOrgEntry, 0, len(mine))
	seen := make(map[int64]struct{}, len(mine))
	for _, o := range mine {
		seen[o.ID] = struct{}{}
		entry, err := s.buildPeopleOrg(ctx, o, userID, domain.OrgRole(o.Role).Manages(), now)
		if err != nil {
			return nil, err
		}
		orgs = append(orgs, entry)
	}
	if isAdmin {
		otherRows, err := s.stores.PeopleAdmin.ListAllOrgsSummary(ctx)
		if err != nil {
			return nil, err
		}
		for _, o := range otherRows {
			if _, ok := seen[o.ID]; ok {
				continue
			}
			orgs = append(orgs, UIPeopleOrgEntry{
				IsOwnSummary: true,
				ID:           o.ID,
				Name:         o.Name,
				State:        o.State,
				MemberCount:  o.MemberCount,
				TeamCount:    o.TeamCount,
			})
		}
	}
	return orgs, nil
}
