package postgres

import (
	"context"

	uiports "odea/server/internal/ports/ui"
)

var (
	_ uiports.UIPeopleRepository      = (*UIRepo)(nil)
	_ uiports.UIPeopleAdminRepository = (*UIRepo)(nil)
)

func (r *UIRepo) ListMyPeopleOrgs(ctx context.Context, userID int64) ([]uiports.UIPeopleOrgSummary, error) {
	var mine []uiports.UIPeopleOrgSummary
	rows, err := r.q(ctx).Query(ctx, `
		SELECT o.id, o.name, o.state, mb.role
		FROM memberships mb
		JOIN organizations o ON o.id = mb.organization_id
		WHERE mb.user_id = $1
		ORDER BY o.name ASC
	`, userID)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var o uiports.UIPeopleOrgSummary
		if err := rows.Scan(&o.ID, &o.Name, &o.State, &o.Role); err != nil {
			rows.Close()
			return nil, err
		}
		mine = append(mine, o)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return mine, nil
}

func (r *UIRepo) ListOrgMembers(ctx context.Context, orgID int64) ([]uiports.UIPeopleMemberRow, error) {
	mRows, err := r.q(ctx).Query(ctx, `
		SELECT u.id, u.login, u.display_name, COALESCE(u.email, ''), u.state, m.role, m.created_at
		FROM memberships m
		JOIN users u ON u.id = m.user_id
		WHERE m.organization_id = $1
		ORDER BY u.login ASC
	`, orgID)
	if err != nil {
		return nil, err
	}
	members := make([]uiports.UIPeopleMemberRow, 0)
	for mRows.Next() {
		var row uiports.UIPeopleMemberRow
		if err := mRows.Scan(&row.UserID, &row.Login, &row.DisplayName, &row.Email, &row.State, &row.Role, &row.JoinedAt); err != nil {
			mRows.Close()
			return nil, err
		}
		members = append(members, row)
	}
	mRows.Close()
	if err := mRows.Err(); err != nil {
		return nil, err
	}
	return members, nil
}

func (r *UIRepo) ListOrgTeams(ctx context.Context, orgID int64) ([]uiports.UIPeopleTeamRow, error) {
	tRows, err := r.q(ctx).Query(ctx, `
		SELECT t.id, t.name, t.is_default, t.created_at,
		       (SELECT COUNT(*) FROM threads th WHERE th.team_id = t.id) AS thread_count
		FROM teams t
		WHERE t.organization_id = $1
		ORDER BY t.is_default DESC, t.name ASC
	`, orgID)
	if err != nil {
		return nil, err
	}
	teams := make([]uiports.UIPeopleTeamRow, 0)
	for tRows.Next() {
		var row uiports.UIPeopleTeamRow
		if err := tRows.Scan(&row.ID, &row.Name, &row.IsDefault, &row.CreatedAt, &row.ThreadCount); err != nil {
			tRows.Close()
			return nil, err
		}
		teams = append(teams, row)
	}
	tRows.Close()
	if err := tRows.Err(); err != nil {
		return nil, err
	}
	return teams, nil
}

func (r *UIRepo) ListOrgTeamMembers(ctx context.Context, orgID int64) ([]uiports.UIPeopleTeamMemberRow, error) {
	tmRows, err := r.q(ctx).Query(ctx, `
		SELECT tm.team_id, u.login
		FROM team_members tm
		JOIN users u ON u.id = tm.user_id
		JOIN teams t ON t.id = tm.team_id
		WHERE t.organization_id = $1
		ORDER BY u.login ASC
	`, orgID)
	if err != nil {
		return nil, err
	}
	out := make([]uiports.UIPeopleTeamMemberRow, 0)
	for tmRows.Next() {
		var row uiports.UIPeopleTeamMemberRow
		if err := tmRows.Scan(&row.TeamID, &row.Login); err != nil {
			tmRows.Close()
			return nil, err
		}
		out = append(out, row)
	}
	tmRows.Close()
	return out, tmRows.Err()
}

func (r *UIRepo) ListOrgInvitations(ctx context.Context, orgID int64) ([]uiports.UIPeopleInvitationRow, error) {
	iRows, err := r.q(ctx).Query(ctx, `
		SELECT i.id, i.team_id, t.name, i.role, i.label, i.email, i.created_at, i.expires_at,
		       i.used_at, i.revoked_at, cu.login, uu.login
		FROM invitations i
		JOIN users cu ON cu.id = i.created_by_user_id
		LEFT JOIN users uu ON uu.id = i.used_by_user_id
		LEFT JOIN teams t ON t.id = i.team_id
		WHERE i.organization_id = $1
		ORDER BY i.created_at DESC, i.id DESC
	`, orgID)
	if err != nil {
		return nil, err
	}
	invitations := make([]uiports.UIPeopleInvitationRow, 0)
	for iRows.Next() {
		var row uiports.UIPeopleInvitationRow
		if err := iRows.Scan(&row.ID, &row.TeamID, &row.TeamName, &row.Role, &row.Label, &row.Email, &row.CreatedAt, &row.ExpiresAt,
			&row.UsedAt, &row.RevokedAt, &row.CreatedBy, &row.UsedBy); err != nil {
			iRows.Close()
			return nil, err
		}
		invitations = append(invitations, row)
	}
	iRows.Close()
	if err := iRows.Err(); err != nil {
		return nil, err
	}
	return invitations, nil
}

func (r *UIRepo) ListOrgFormerMembers(ctx context.Context, orgID int64) ([]uiports.UIPeopleFormerRow, error) {
	fRows, err := r.q(ctx).Query(ctx, `
		SELECT u.login, u.display_name, COALESCE(u.email, ''), u.state,
		       (SELECT COUNT(*) FROM memberships WHERE user_id = u.id) AS elsewhere
		FROM users u
		WHERE u.platform_admin = FALSE
		  AND u.id IN (SELECT used_by_user_id FROM invitations
		               WHERE organization_id = $1 AND used_by_user_id IS NOT NULL)
		  AND u.id NOT IN (SELECT user_id FROM memberships WHERE organization_id = $1)
		ORDER BY u.login ASC
	`, orgID)
	if err != nil {
		return nil, err
	}
	former := make([]uiports.UIPeopleFormerRow, 0)
	for fRows.Next() {
		var row uiports.UIPeopleFormerRow
		if err := fRows.Scan(&row.Login, &row.DisplayName, &row.Email, &row.State, &row.Elsewhere); err != nil {
			fRows.Close()
			return nil, err
		}
		former = append(former, row)
	}
	fRows.Close()
	if err := fRows.Err(); err != nil {
		return nil, err
	}
	return former, nil
}

func (r *UIRepo) ListAllOrgsSummary(ctx context.Context) ([]uiports.UIPeopleOtherOrgRow, error) {
	oRows, err := r.q(ctx).Query(ctx, `
		SELECT o.id, o.name, o.state,
		       (SELECT COUNT(*) FROM memberships mb WHERE mb.organization_id = o.id),
		       (SELECT COUNT(*) FROM teams t WHERE t.organization_id = o.id)
		FROM organizations o
		ORDER BY o.name ASC
	`)
	if err != nil {
		return nil, err
	}
	orgs := make([]uiports.UIPeopleOtherOrgRow, 0)
	for oRows.Next() {
		var row uiports.UIPeopleOtherOrgRow
		if err := oRows.Scan(&row.ID, &row.Name, &row.State, &row.MemberCount, &row.TeamCount); err != nil {
			oRows.Close()
			return nil, err
		}
		orgs = append(orgs, row)
	}
	oRows.Close()
	if err := oRows.Err(); err != nil {
		return nil, err
	}
	return orgs, nil
}
