package ui

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"odea/server/internal/domain"
	uiports "odea/server/internal/ports/ui"
	"odea/shared/apiv3"
)

// UIRemoveTeamMemberResult holds the resolved login and withdrawn thread IDs after removing a team member.
type UIRemoveTeamMemberResult struct {
	Login       string
	ThreadsLeft []int64
}

type UIOrgDepartureResult struct {
	Login       string
	ThreadsLeft []int64
}

// AddTeamMember adds an organization member to a team after verifying manager rights.
func (s *Service) AddTeamMember(ctx context.Context, actorUserID, teamID int64, rawLogin string) (string, error) {
	team, err := s.requireTeamOrgManager(ctx, actorUserID, teamID)
	if err != nil {
		return "", err
	}
	member, err := s.resolveOrgMember(ctx, team.OrganizationID, rawLogin)
	if err != nil {
		return "", err
	}
	now := s.clock.Now().UTC()
	if err := s.stores.OrgMembers.AddTeamMemberTx(ctx, actorUserID, teamID, member.UserID, member.Login, now); err != nil {
		return "", err
	}
	return member.Login, nil
}

func (s *Service) RemoveTeamMember(ctx context.Context, actorUserID, teamID int64, rawLogin string) (UIRemoveTeamMemberResult, error) {
	team, err := s.requireTeamOrgManager(ctx, actorUserID, teamID)
	if err != nil {
		return UIRemoveTeamMemberResult{}, err
	}
	member, err := s.resolveOrgMember(ctx, team.OrganizationID, rawLogin)
	if err != nil {
		return UIRemoveTeamMemberResult{}, err
	}
	now := s.clock.Now().UTC()
	threadsLeft, err := s.stores.OrgMembers.RemoveTeamMemberTx(ctx, uiports.RemoveTeamMemberTxParams{
		ActorUserID:  actorUserID,
		TeamID:       teamID,
		TargetUserID: member.UserID,
		TargetLogin:  member.Login,
		Now:          now,
	})
	if err != nil {
		return UIRemoveTeamMemberResult{}, err
	}
	return UIRemoveTeamMemberResult{
		Login:       member.Login,
		ThreadsLeft: threadsLeft,
	}, nil
}

func (s *Service) LeaveOrganization(ctx context.Context, actorUserID, orgID int64) (UIOrgDepartureResult, error) {
	return s.orgDeparture(ctx, actorUserID, orgID, "")
}

func (s *Service) RemoveOrgMember(ctx context.Context, actorUserID, orgID int64, rawLogin string) (UIOrgDepartureResult, error) {
	return s.orgDeparture(ctx, actorUserID, orgID, strings.TrimSpace(rawLogin))
}

func (s *Service) orgDeparture(ctx context.Context, actorUserID, orgID int64, targetLoginParam string) (UIOrgDepartureResult, error) {
	rights, err := s.stores.OrgAdmin.GetOrgRights(ctx, actorUserID, orgID)
	if err != nil {
		return UIOrgDepartureResult{}, err
	}
	if !rights.OrgExists || rights.Role == "" {
		return UIOrgDepartureResult{}, errUnknownOrg()
	}

	targetID, targetLogin, targetRole, err := s.resolveDepartureTarget(ctx, actorUserID, orgID, rights.Role, targetLoginParam)
	if err != nil {
		return UIOrgDepartureResult{}, err
	}
	if targetID != actorUserID {
		if !orgRightsIsManager(rights) {
			return UIOrgDepartureResult{}, errNotOrgManager()
		}
		if targetRole == "owner" && rights.Role != "owner" {
			return UIOrgDepartureResult{}, errOrgRoleTooHigh()
		}
	}

	now := s.clock.Now().UTC()
	threadsLeft, err := s.stores.OrgMembers.OrgDepartureTx(ctx, uiports.OrgDepartureTxParams{
		ActorUserID:  actorUserID,
		OrgID:        orgID,
		TargetUserID: targetID,
		TargetLogin:  targetLogin,
		TargetRole:   targetRole,
		Now:          now,
	})
	if err != nil {
		if errors.Is(err, uiports.ErrLastOrgOwner) {
			return UIOrgDepartureResult{}, domain.Conflict(
				apiv3.CodeLastOwner,
				"This is the last owner of the organization.",
				"Invite another owner first.",
			)
		}
		return UIOrgDepartureResult{}, err
	}
	return UIOrgDepartureResult{
		Login:       targetLogin,
		ThreadsLeft: threadsLeft,
	}, nil
}

// UIOrgMemberRoleResult holds the resolved login and the new role of an organization member.
type UIOrgMemberRoleResult struct {
	Login string
	Role  domain.OrgRole
}

func (s *Service) ChangeOrgMemberRole(ctx context.Context, actorUserID, orgID int64, rawLogin, rawRole string) (UIOrgMemberRoleResult, error) {
	rights, err := s.stores.OrgAdmin.GetOrgRights(ctx, actorUserID, orgID)
	if err != nil {
		return UIOrgMemberRoleResult{}, err
	}
	if !rights.OrgExists || rights.Role == "" {
		return UIOrgMemberRoleResult{}, errUnknownOrg()
	}
	role := domain.OrgRole(strings.TrimSpace(rawRole))
	if !role.Valid() {
		return UIOrgMemberRoleResult{}, domain.InvalidInput(
			apiv3.CodeInvalidField,
			fmt.Sprintf("Unknown role %q.", rawRole),
			"Choose one of: owner, admin, member, guest.",
			apiv3.FieldProblem{Name: "role", Problem: "invalid_value"},
		)
	}
	member, err := s.resolveOrgMember(ctx, orgID, rawLogin)
	if err != nil {
		return UIOrgMemberRoleResult{}, err
	}
	now := s.clock.Now().UTC()
	err = s.stores.OrgMembers.ChangeOrgMemberRoleTx(ctx, uiports.ChangeOrgMemberRoleTxParams{
		ActorUserID:  actorUserID,
		OrgID:        orgID,
		TargetUserID: member.UserID,
		TargetLogin:  member.Login,
		Role:         role,
		Now:          now,
	})
	if err != nil {
		return UIOrgMemberRoleResult{}, err
	}
	return UIOrgMemberRoleResult{Login: member.Login, Role: role}, nil
}

func (s *Service) SetOrgAccountState(ctx context.Context, actorUserID, orgID int64, rawLogin, targetState string) (string, error) {
	loginParam := strings.ToLower(strings.TrimSpace(rawLogin))
	rights, err := s.stores.OrgAdmin.GetOrgRights(ctx, actorUserID, orgID)
	if err != nil {
		return "", err
	}
	if !rights.OrgExists || rights.Role == "" {
		return "", errUnknownOrg()
	}
	if !orgRightsIsManager(rights) {
		return "", errNotOrgManager()
	}

	target, err := s.loadValidatedAccountStateTarget(ctx, actorUserID, orgID, rights.Role, loginParam)
	if err != nil {
		return "", err
	}

	now := s.clock.Now().UTC()
	err = s.stores.OrgAccountState.SetOrgAccountStateTx(ctx, uiports.SetOrgAccountStateTxParams{
		ActorUserID:  actorUserID,
		OrgID:        orgID,
		TargetUserID: target.UserID,
		TargetLogin:  target.Login,
		TargetRole:   target.Role,
		TargetState:  targetState,
		Now:          now,
	})
	if err != nil {
		if errors.Is(err, uiports.ErrLastActiveOrgAdmin) {
			return "", domain.Conflict(
				apiv3.CodeLastAdmin,
				"This is the last active admin of the organization.",
				"Appoint another admin first.",
			)
		}
		return "", err
	}
	return target.Login, nil
}

func (s *Service) requireTeamOrgManager(ctx context.Context, actorUserID, teamID int64) (uiports.UITeamSummary, error) {
	team, err := s.stores.OrgTeamsAdmin.GetTeamSummary(ctx, teamID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return uiports.UITeamSummary{}, errUnknownOrg()
		}
		return uiports.UITeamSummary{}, err
	}
	rights, err := s.stores.OrgAdmin.GetOrgRights(ctx, actorUserID, team.OrganizationID)
	if err != nil {
		return uiports.UITeamSummary{}, err
	}
	if !orgRightsSeesOrg(rights) {
		return uiports.UITeamSummary{}, errUnknownOrg()
	}
	if !orgRightsIsManager(rights) {
		return uiports.UITeamSummary{}, errNotOrgManager()
	}
	return team, nil
}

func (s *Service) resolveOrgMember(ctx context.Context, orgID int64, rawLogin string) (uiports.UIOrgMemberRow, error) {
	normLogin := strings.ToLower(strings.TrimSpace(rawLogin))
	member, err := s.stores.OrgMembers.GetOrgMemberByLogin(ctx, orgID, normLogin)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return uiports.UIOrgMemberRow{}, domain.NotFound(
				apiv3.CodeNotMember,
				fmt.Sprintf("%q is not a member of the organization.", rawLogin),
				"Invite them first.",
			)
		}
		return uiports.UIOrgMemberRow{}, err
	}
	return member, nil
}

func (s *Service) resolveDepartureTarget(
	ctx context.Context,
	actorUserID, orgID int64,
	actorRole, targetLoginParam string,
) (int64, string, string, error) {
	if targetLoginParam == "" {
		login, err := s.stores.OrgMembers.GetUserLoginByID(ctx, actorUserID)
		if err != nil {
			return 0, "", "", err
		}
		return actorUserID, login, actorRole, nil
	}
	member, err := s.resolveOrgMember(ctx, orgID, targetLoginParam)
	if err != nil {
		return 0, "", "", err
	}
	return member.UserID, member.Login, member.Role, nil
}

func (s *Service) loadValidatedAccountStateTarget(
	ctx context.Context,
	actorUserID, orgID int64,
	actorRole, loginParam string,
) (uiports.UIOrgAccountStateRow, error) {
	target, err := s.stores.OrgAccountState.GetOrgAccountStateTarget(ctx, orgID, loginParam)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return uiports.UIOrgAccountStateRow{}, errUnknownOrgAccount(loginParam)
		}
		return uiports.UIOrgAccountStateRow{}, err
	}
	if target.Role == nil && !target.InvitedHere {
		return uiports.UIOrgAccountStateRow{}, errUnknownOrgAccount(target.Login)
	}
	if target.UserID == actorUserID {
		return uiports.UIOrgAccountStateRow{}, domain.Conflict(
			apiv3.CodeSelf,
			"You cannot disable your own account.",
			"Ask another organization admin.",
		)
	}
	if target.PlatformAdmin {
		return uiports.UIOrgAccountStateRow{}, domain.Forbidden(
			apiv3.CodePlatformAdmin,
			"This is the platform admin account.",
			"This account cannot be modified from an organization.",
		)
	}
	if target.Role != nil && *target.Role == "owner" && actorRole != "owner" {
		return uiports.UIOrgAccountStateRow{}, errOrgRoleTooHigh()
	}
	if target.OtherOrgsCount > 0 {
		return uiports.UIOrgAccountStateRow{}, domain.Conflict(
			apiv3.CodeOtherOrganization,
			fmt.Sprintf("%q belongs to another organization.", target.Login),
			"Remove them from this organization instead.",
		)
	}
	return target, nil
}

func errOrgRoleTooHigh() error {
	return domain.Forbidden(
		apiv3.CodeRoleTooHigh,
		"An admin cannot grant or remove the owner role.",
		"Ask an owner of the organization.",
	)
}

func errUnknownOrgAccount(login string) error {
	return domain.NotFound(
		apiv3.CodeUnknownAccount,
		fmt.Sprintf("%q is not an account of this organization.", login),
		"Reload the People screen.",
	)
}
