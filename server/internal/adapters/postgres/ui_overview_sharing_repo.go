package postgres

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	uiports "odea/server/internal/ports/ui"
)

var _ uiports.UIOverviewSharingRepository = (*UIRepo)(nil)

// ListOverviewAvailabilities returns active team availabilities visible to userID.
func (r *UIRepo) ListOverviewAvailabilities(ctx context.Context, userID int64, now time.Time) ([]uiports.UIOverviewAvailabilityRow, error) {
	rows, err := r.q(ctx).Query(ctx, `
		SELECT av.id, av.agent_id, a.name, a.agent_type,
		       m.owner_user_id, COALESCE(NULLIF(u.display_name, ''), u.login),
		       av.team_id, tm.name, org.id, org.name,
		       av.direction, av.expires_at,
		       av.liaison_session_id, s.code, COALESCE(s.role, ''), s.ended_at, tm.context_tags
		FROM availabilities av
		JOIN agents a ON a.id = av.agent_id
		JOIN machines m ON m.id = a.machine_id
		JOIN users u ON u.id = m.owner_user_id
		JOIN teams tm ON tm.id = av.team_id
		JOIN organizations org ON org.id = tm.organization_id
		LEFT JOIN sessions s ON s.id = av.liaison_session_id
		WHERE av.revoked_at IS NULL
		  AND (av.expires_at IS NULL OR av.expires_at > $2)
		  AND (
		    m.owner_user_id = $1
		    OR EXISTS (
		      SELECT 1
		      FROM team_members tmem
		      LEFT JOIN memberships mb ON mb.organization_id = tm.organization_id AND mb.user_id = tmem.user_id
		      WHERE tmem.team_id = av.team_id
		        AND tmem.user_id = $1
		        AND COALESCE(mb.role, 'member') <> 'guest'
		    )
		  )
		ORDER BY av.team_id ASC, a.name ASC, av.id ASC
	`, userID, now)
	if err != nil {
		return nil, fmt.Errorf("list overview availabilities: %w", err)
	}
	defer rows.Close()

	var out []uiports.UIOverviewAvailabilityRow
	for rows.Next() {
		var row uiports.UIOverviewAvailabilityRow
		if err := rows.Scan(
			&row.ID, &row.AgentID, &row.AgentName, &row.AgentType,
			&row.OwnerUserID, &row.OwnerDisplayName,
			&row.TeamID, &row.TeamName, &row.OrgID, &row.OrgName,
			&row.Direction, &row.ExpiresAt,
			&row.LiaisonSessionID, &row.LiaisonCode, &row.LiaisonRole, &row.LiaisonEndedAt, &row.TeamContextTags,
		); err != nil {
			continue
		}
		out = append(out, row)
	}
	return out, nil
}

// ListOverviewUserTeams returns non-guest team memberships of userID.
func (r *UIRepo) ListOverviewUserTeams(ctx context.Context, userID int64) ([]uiports.UIOverviewUserTeamRow, error) {
	rows, err := r.q(ctx).Query(ctx, `
		SELECT tm.id, tm.name, tm.is_default, org.id, org.name, tm.context_tags
		FROM teams tm
		JOIN organizations org ON org.id = tm.organization_id
		JOIN team_members tmem ON tmem.team_id = tm.id AND tmem.user_id = $1
		LEFT JOIN memberships mb ON mb.organization_id = org.id AND mb.user_id = $1
		WHERE COALESCE(mb.role, 'member') <> 'guest'
		ORDER BY org.id ASC, tm.is_default DESC, tm.name ASC, tm.id ASC
	`, userID)
	if err != nil {
		return nil, fmt.Errorf("list overview user teams: %w", err)
	}
	defer rows.Close()

	var out []uiports.UIOverviewUserTeamRow
	for rows.Next() {
		var row uiports.UIOverviewUserTeamRow
		if rows.Scan(&row.ID, &row.Name, &row.IsDefault, &row.OrgID, &row.OrgName, &row.TeamContextTags) == nil {
			out = append(out, row)
		}
	}
	return out, nil
}

const loadOverviewTeamRosterSQL = `
SELECT
	COALESCE((
		SELECT json_agg(json_build_object(
			'team_id', tmem.team_id,
			'user_id', u.id,
			'display_name', COALESCE(NULLIF(u.display_name, ''), u.login),
			'has_machine', EXISTS (
				SELECT 1
				FROM machines m
				WHERE m.owner_user_id = u.id
				  AND m.kind = 'machine'
				  AND m.is_operator = FALSE
				  AND m.is_interface = FALSE
				  AND m.retired_at IS NULL
			)
		) ORDER BY tmem.team_id ASC, COALESCE(NULLIF(u.display_name, ''), u.login) ASC, u.id ASC)
		FROM team_members tmem
		JOIN users u ON u.id = tmem.user_id
		WHERE tmem.team_id = ANY($1::bigint[])
	), '[]'::json),
	COALESCE((
		SELECT json_agg(json_build_object(
			'id', org.id,
			'name', org.name,
			'member_count', (SELECT COUNT(*) FROM memberships mb WHERE mb.organization_id = org.id AND mb.role <> 'guest'),
			'team_count', (SELECT COUNT(*) FROM teams t WHERE t.organization_id = org.id)
		) ORDER BY org.id ASC)
		FROM organizations org
		WHERE org.id = ANY($2::bigint[])
	), '[]'::json)
`

type overviewTeamMemberJSONRow struct {
	TeamID      int64  `json:"team_id"`
	UserID      int64  `json:"user_id"`
	DisplayName string `json:"display_name"`
	HasMachine  bool   `json:"has_machine"`
}

type overviewOrgCountJSONRow struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	MemberCount int    `json:"member_count"`
	TeamCount   int    `json:"team_count"`
}

// LoadOverviewTeamRoster returns the members of teamIDs and the counts of orgIDs in one read.
func (r *UIRepo) LoadOverviewTeamRoster(ctx context.Context, teamIDs, orgIDs []int64) (uiports.UIOverviewTeamRoster, error) {
	var roster uiports.UIOverviewTeamRoster
	if len(teamIDs) == 0 {
		return roster, nil
	}
	var membersJSON, orgsJSON []byte
	if err := r.q(ctx).QueryRow(ctx, loadOverviewTeamRosterSQL, teamIDs, orgIDs).Scan(&membersJSON, &orgsJSON); err != nil {
		return roster, fmt.Errorf("load overview team roster: %w", err)
	}
	var members []overviewTeamMemberJSONRow
	if err := json.Unmarshal(membersJSON, &members); err != nil {
		return roster, fmt.Errorf("decode overview team members: %w", err)
	}
	var orgs []overviewOrgCountJSONRow
	if err := json.Unmarshal(orgsJSON, &orgs); err != nil {
		return roster, fmt.Errorf("decode overview organization counts: %w", err)
	}
	for _, member := range members {
		roster.Members = append(roster.Members, uiports.UIOverviewTeamMemberRow(member))
	}
	for _, org := range orgs {
		roster.Orgs = append(roster.Orgs, uiports.UIOverviewOrgCountRow(org))
	}
	return roster, nil
}

// ListSessionThreadLinks returns distinct (session_id, thread_id) participation pairs for sessionIDs.
func (r *UIRepo) ListSessionThreadLinks(ctx context.Context, sessionIDs []int64) ([]uiports.UISessionThreadLink, error) {
	if len(sessionIDs) == 0 {
		return nil, nil
	}
	rows, err := r.q(ctx).Query(ctx, `
		SELECT DISTINCT tp.session_id, tp.thread_id
		FROM thread_participants tp
		WHERE tp.session_id = ANY($1::bigint[])
	`, sessionIDs)
	if err != nil {
		return nil, fmt.Errorf("list session thread links: %w", err)
	}
	defer rows.Close()

	var out []uiports.UISessionThreadLink
	for rows.Next() {
		var row uiports.UISessionThreadLink
		if rows.Scan(&row.SessionID, &row.ThreadID) == nil {
			out = append(out, row)
		}
	}
	return out, nil
}
