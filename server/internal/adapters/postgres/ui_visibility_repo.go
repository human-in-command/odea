package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
	uiports "odea/server/internal/ports/ui"
)

var (
	_ uiports.UITeamVisibilityRepository = (*UIRepo)(nil)
	_ uiports.UIVisibilityRepository     = (*UIRepo)(nil)
)

func (r *UIRepo) ListUserTeamIDs(ctx context.Context, userID int64) ([]int64, error) {
	rows, err := r.q(ctx).Query(ctx, `
				SELECT tm.team_id
				FROM team_members tm
				JOIN teams team ON team.id = tm.team_id
				LEFT JOIN memberships mb ON mb.organization_id = team.organization_id AND mb.user_id = tm.user_id
				WHERE tm.user_id = $1 AND COALESCE(mb.role, 'member') <> 'guest'
			`, userID)
	if err != nil {
		return nil, fmt.Errorf("list user teams: %w", err)
	}
	defer rows.Close()
	var out []int64
	for rows.Next() {
		var id int64
		if rows.Scan(&id) == nil {
			out = append(out, id)
		}
	}
	return out, nil
}

func (r *UIRepo) ListTeamThreadRefs(ctx context.Context, teamIDs []int64) ([]uiports.UITeamThreadRef, error) {
	rows, err := r.q(ctx).Query(ctx, `
		SELECT t.team_id, t.id
		FROM threads t
		WHERE t.team_id = ANY($1::bigint[]) AND t.state <> 'archived'
	`, teamIDs)
	if err != nil {
		return nil, fmt.Errorf("list team threads: %w", err)
	}
	defer rows.Close()
	var out []uiports.UITeamThreadRef
	for rows.Next() {
		var ref uiports.UITeamThreadRef
		if rows.Scan(&ref.TeamID, &ref.ThreadID) == nil {
			out = append(out, ref)
		}
	}
	return out, nil
}

func (r *UIRepo) ListUserTeamAvailabilities(ctx context.Context, teamIDs []int64, userID int64) ([]uiports.UITeamAvailabilityRef, error) {
	rows, err := r.q(ctx).Query(ctx, `
		SELECT av.team_id, a.repo, a.machine_id
		FROM availabilities av
		JOIN agents a ON a.id = av.agent_id
		JOIN machines m ON m.id = a.machine_id
		WHERE av.team_id = ANY($1::bigint[]) AND m.owner_user_id = $2
	`, teamIDs, userID)
	if err != nil {
		return nil, fmt.Errorf("list team availabilities: %w", err)
	}
	defer rows.Close()
	var out []uiports.UITeamAvailabilityRef
	for rows.Next() {
		var ref uiports.UITeamAvailabilityRef
		if rows.Scan(&ref.TeamID, &ref.Repo, &ref.MachineID) == nil {
			out = append(out, ref)
		}
	}
	return out, nil
}

func (r *UIRepo) ListThreadTeamNames(ctx context.Context, threadIDs []int64) (map[int64]string, error) {
	rows, err := r.q(ctx).Query(ctx, `
		SELECT t.id, COALESCE(tm.name, '')
		FROM threads t
		LEFT JOIN teams tm ON tm.id = t.team_id
		WHERE t.id = ANY($1::bigint[]) AND t.scope = 'team'
	`, threadIDs)
	if err != nil {
		return nil, fmt.Errorf("list thread team names: %w", err)
	}
	defer rows.Close()
	out := make(map[int64]string)
	for rows.Next() {
		var tid int64
		var name string
		if rows.Scan(&tid, &name) == nil && name != "" {
			out[tid] = name
		}
	}
	return out, nil
}

func (r *UIRepo) ListAgentAvailabilityRefs(ctx context.Context, teamID int64, agentIDs []int64, now time.Time) map[int64]string {
	return lookupAgentAvailabilityRefs(ctx, r.q(ctx), teamID, agentIDs, now)
}

func (r *UIRepo) ListAgentAvailabilityRefsByTeams(ctx context.Context, teamIDs []int64, agentIDs []int64, now time.Time) map[int64]map[int64]string {
	return lookupAgentAvailabilityRefsByTeams(ctx, r.q(ctx), teamIDs, agentIDs, now)
}

func (r *UIRepo) GetSessionThreadReceipt(ctx context.Context, sessionID, threadID int64) (int64, error) {
	var receiptID int64
	err := r.q(ctx).QueryRow(ctx, `
			SELECT COALESCE(received_upto, 0)
			FROM thread_receipts
			WHERE session_id = $1 AND thread_id = $2
		`, sessionID, threadID).Scan(&receiptID)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, domain.ErrNotFound
	}
	return receiptID, err
}

func (r *UIRepo) ListBreadcrumbs(ctx context.Context, q uiports.UIBreadcrumbQuery) ([]uiports.UIBreadcrumbRow, error) {
	query, args := breadcrumbsQuery(q)
	rows, err := r.q(ctx).Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list breadcrumbs: %w", err)
	}
	defer rows.Close()
	var out []uiports.UIBreadcrumbRow
	for rows.Next() {
		var (
			row           uiports.UIBreadcrumbRow
			keyID         *string
			toOwnerUserID int64
		)
		if err := rows.Scan(&row.ID, &row.Kind, &row.Line, &keyID, &toOwnerUserID, &row.ThreadID, &row.CreatedAt, &row.FromAgentID, &row.FromName, &row.FromMachine); err != nil {
			return nil, fmt.Errorf("scan breadcrumb: %w", err)
		}
		if row.Line, err = r.crypto.readBreadcrumbLine(row.ThreadID, toOwnerUserID, keyID, row.Line); err != nil {
			return nil, fmt.Errorf("open breadcrumb %d line: %w", row.ID, err)
		}
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate breadcrumbs: %w", err)
	}
	return out, nil
}

// breadcrumbsQuery returns the query listing the caller's breadcrumbs: a
// session sees the ones addressed to its agent, anyone else the ones addressed
// to their human agent.
func breadcrumbsQuery(q uiports.UIBreadcrumbQuery) (string, []any) {
	if q.ForSession {
		return `
			SELECT b.id, b.kind, b.line, b.content_key_id, COALESCE(ta.user_id, tm.owner_user_id, 0), b.thread_id, b.created_at,
			       b.from_agent, fa.name, fm.name
			FROM breadcrumbs b
			JOIN agents ta ON ta.id = b.to_agent
			LEFT JOIN machines tm ON tm.id = ta.machine_id
			LEFT JOIN agents fa ON fa.id = b.from_agent
			LEFT JOIN machines fm ON fm.id = fa.machine_id
			WHERE b.to_agent = $1
			  AND (b.to_session IS NULL OR b.to_session = $2)
			  AND b.id > $3
			ORDER BY b.id ASC
			LIMIT $4
		`, []any{q.AgentID, q.SessionID, q.AfterID, q.Limit + 1}
	}
	return `
		SELECT b.id, b.kind, b.line, b.content_key_id, COALESCE(ta.user_id, tm.owner_user_id, 0), b.thread_id, b.created_at,
		       b.from_agent, fa.name, fm.name
		FROM breadcrumbs b
		JOIN agents ta ON ta.id = b.to_agent
		LEFT JOIN machines tm ON tm.id = ta.machine_id
		LEFT JOIN agents fa ON fa.id = b.from_agent
		LEFT JOIN machines fm ON fm.id = fa.machine_id
		WHERE ta.user_id = $1
		  AND ta.agent_type = 'human'
		  AND b.id > $2
		ORDER BY b.id ASC
		LIMIT $3
	`, []any{q.UserID, q.AfterID, q.Limit + 1}
}

func (r *UIRepo) ResolveTextRefs(ctx context.Context, viewerUserID int64, t uiports.UITextRefTargets) ([]uiports.UITextRefRow, error) {
	visSQL := uiUserSeesThreadSQLParam("$1")
	rows, err := r.q(ctx).Query(ctx, `
		SELECT 'thread' AS kind,
		       t.id AS id,
		       t.id AS thread_id,
		       0::bigint AS content_thread_id,
		       NULL::text AS content_key_id,
		       t.subject AS title,
		       '' AS thread_title,
		       t.content_key_id AS thread_key_id,
		       '' AS author_name,
		       '' AS agent_type,
		       0::bigint AS owner_user_id,
		       '' AS owner_display_name,
		       NULL::timestamptz AS created_at
		FROM threads t
		WHERE t.id = ANY($2::bigint[])
		  AND `+visSQL+`
		UNION ALL
		SELECT 'msg' AS kind,
		       m.id AS id,
		       m.thread_id AS thread_id,
		       0::bigint AS content_thread_id,
		       NULL::text AS content_key_id,
		       '' AS title,
		       t.subject AS thread_title,
		       t.content_key_id AS thread_key_id,
		       COALESCE(a.name, '') AS author_name,
		       COALESCE(a.agent_type, '') AS agent_type,
		       COALESCE(a.user_id, mc.owner_user_id, 0) AS owner_user_id,
		       COALESCE(NULLIF(u.display_name, ''), NULLIF(u.login, ''), '') AS owner_display_name,
		       m.created_at AS created_at
		FROM messages m
		JOIN threads t ON t.id = m.thread_id
		LEFT JOIN agents a ON a.id = m.author_agent
		LEFT JOIN machines mc ON mc.id = a.machine_id
		LEFT JOIN users u ON u.id = COALESCE(a.user_id, mc.owner_user_id)
		WHERE m.id = ANY($3::bigint[])
		  AND m.deleted_at IS NULL
		  AND `+visSQL+`
		UNION ALL
		SELECT 'doc' AS kind,
		       d.id AS id,
		       d.thread_id AS thread_id,
		       d.thread_id AS content_thread_id,
		       d.content_key_id AS content_key_id,
		       d.title AS title,
		       t.subject AS thread_title,
		       t.content_key_id AS thread_key_id,
		       '' AS author_name,
		       '' AS agent_type,
		       0::bigint AS owner_user_id,
		       '' AS owner_display_name,
		       NULL::timestamptz AS created_at
		FROM documents d
		JOIN threads t ON t.id = d.thread_id
		WHERE d.id = ANY($4::bigint[])
		  AND `+visSQL+`
		UNION ALL
		SELECT CASE WHEN dt.is_origin THEN 'deck_origin' ELSE 'deck' END AS kind,
		       dk.id AS id,
		       dt.thread_id AS thread_id,
		       dk.thread_id AS content_thread_id,
		       dk.content_key_id AS content_key_id,
		       dk.title AS title,
		       t.subject AS thread_title,
		       t.content_key_id AS thread_key_id,
		       '' AS author_name,
		       '' AS agent_type,
		       0::bigint AS owner_user_id,
		       '' AS owner_display_name,
		       NULL::timestamptz AS created_at
		FROM deck_threads dt
		JOIN decks dk ON dk.id = dt.deck_id
		JOIN threads t ON t.id = dt.thread_id
		WHERE dk.id = ANY($4::bigint[])
		  AND `+visSQL+`
	`, viewerUserID, t.ThreadIDs, t.MessageIDs, t.DocumentIDs)
	if err != nil {
		return nil, fmt.Errorf("resolve text refs: %w", err)
	}
	defer rows.Close()
	var out []uiports.UITextRefRow
	for rows.Next() {
		row, err := r.scanTextRefRow(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate text refs: %w", err)
	}
	return out, nil
}

func (r *UIRepo) scanTextRefRow(rows pgx.Rows) (uiports.UITextRefRow, error) {
	var (
		row             uiports.UITextRefRow
		contentThreadID int64
		contentKeyID    *string
		threadKeyID     *string
	)
	if err := rows.Scan(
		&row.Kind, &row.ID, &row.ThreadID, &contentThreadID, &contentKeyID, &row.Title, &row.ThreadTitle, &threadKeyID,
		&row.AuthorName, &row.AgentType, &row.OwnerUserID, &row.OwnerDisplayName, &row.CreatedAt,
	); err != nil {
		return uiports.UITextRefRow{}, fmt.Errorf("scan text ref: %w", err)
	}
	var err error
	if row.Kind == "thread" {
		if row.Title, err = r.crypto.readThreadText(row.ThreadID, "subject", threadKeyID, row.Title); err != nil {
			return uiports.UITextRefRow{}, fmt.Errorf("open thread %d subject: %w", row.ThreadID, err)
		}
		return row, nil
	}
	if row.ThreadTitle, err = r.crypto.readThreadText(row.ThreadID, "subject", threadKeyID, row.ThreadTitle); err != nil {
		return uiports.UITextRefRow{}, fmt.Errorf("open thread %d subject: %w", row.ThreadID, err)
	}
	switch row.Kind {
	case "doc":
		if row.Title, err = r.crypto.openText("documents", "title", contentThreadID, contentKeyID, row.Title); err != nil {
			return uiports.UITextRefRow{}, fmt.Errorf("decrypt document %d ref title: %w", row.ID, err)
		}
	case "deck", "deck_origin":
		if row.Title, err = r.crypto.openText("decks", "title", contentThreadID, contentKeyID, row.Title); err != nil {
			return uiports.UITextRefRow{}, fmt.Errorf("decrypt deck %d ref title: %w", row.ID, err)
		}
	}
	return row, nil
}
