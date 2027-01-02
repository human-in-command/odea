package postgres

import (
	"context"
	"fmt"
	"time"

	"odea/server/internal/domain"
	uiports "odea/server/internal/ports/ui"
)

var (
	_ uiports.UIOverviewThreadsRepository       = (*UIRepo)(nil)
	_ uiports.UIOverviewThreadMembersRepository = (*UIRepo)(nil)
)

func (r *UIRepo) ListOverviewThreads(ctx context.Context, userID int64, windowStart time.Time, allTime bool) ([]uiports.UIOverviewThreadRow, error) {
	rows, err := r.q(ctx).Query(ctx, `
		SELECT id, subject, content_key_id, state, type, last_activity_at,
		       scope, team_id, team_visibility, team_name, org_name, team_context_tags
		FROM (
			(
				SELECT t.id, t.subject, t.content_key_id, t.state, t.type, t.last_activity_at,
				       t.scope, t.team_id, COALESCE(t.team_visibility, 'team') AS team_visibility,
				       COALESCE(tm_info.name, '') AS team_name, COALESCE(org_info.name, '') AS org_name,
				       COALESCE(tm_info.context_tags, '{}') AS team_context_tags
				FROM threads t
				LEFT JOIN teams tm_info ON tm_info.id = t.team_id
				LEFT JOIN organizations org_info ON org_info.id = tm_info.organization_id
				WHERE t.state = 'open'
				  AND `+uiUserSeesThreadSQL+`
				ORDER BY t.last_activity_at DESC, t.id DESC
				LIMIT 500
			)
			UNION ALL
			(
				SELECT t.id, t.subject, t.content_key_id, t.state, t.type, t.last_activity_at,
				       t.scope, t.team_id, COALESCE(t.team_visibility, 'team') AS team_visibility,
				       COALESCE(tm_info.name, '') AS team_name, COALESCE(org_info.name, '') AS org_name,
				       COALESCE(tm_info.context_tags, '{}') AS team_context_tags
				FROM threads t
				LEFT JOIN teams tm_info ON tm_info.id = t.team_id
				LEFT JOIN organizations org_info ON org_info.id = tm_info.organization_id
				WHERE t.state <> 'open' AND t.state <> 'archived'
				  AND ($2::boolean OR t.last_activity_at >= $3)
				  AND `+uiUserSeesThreadSQL+`
				ORDER BY t.last_activity_at DESC, t.id DESC
				LIMIT 200
			)
		) combined
		ORDER BY (state = 'open') DESC, last_activity_at DESC, id DESC
	`, userID, allTime, windowStart)
	if err != nil {
		return nil, fmt.Errorf("list overview threads: %w", err)
	}
	defer rows.Close()

	var out []uiports.UIOverviewThreadRow
	for rows.Next() {
		var (
			row   uiports.UIOverviewThreadRow
			keyID *string
			state string
		)
		if err := rows.Scan(
			&row.ID, &row.Subject, &keyID, &state, &row.Type, &row.LastActivityAt,
			&row.Scope, &row.TeamID, &row.TeamVisibility, &row.TeamName, &row.OrgName, &row.TeamContextTags,
		); err != nil {
			return nil, fmt.Errorf("scan overview thread: %w", err)
		}
		if row.Subject, err = r.crypto.readThreadText(row.ID, "subject", keyID, row.Subject); err != nil {
			return nil, fmt.Errorf("open thread %d subject: %w", row.ID, err)
		}
		row.State = domain.ThreadState(state)
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate overview threads: %w", err)
	}
	return out, nil
}

func (r *UIRepo) ListOverviewThreadMessages(ctx context.Context, threadIDs []int64, windowStart time.Time) ([]uiports.UIOverviewThreadMessageRow, error) {
	if len(threadIDs) == 0 {
		return nil, nil
	}
	rows, err := r.q(ctx).Query(ctx, `
		SELECT m.thread_id, m.created_at, COALESCE(s.code, ''), m.author_agent,
		       COALESCE(a.agent_type, ''), COALESCE(a.name, ''), COALESCE(mach.name, ''),
		       COALESCE(a.user_id, mach.owner_user_id, 0),
		       COALESCE(NULLIF(au.display_name, ''), au.login, ''), COALESCE(s.id, 0)
		FROM messages m
		LEFT JOIN sessions s ON s.id = m.author_session
		LEFT JOIN agents a ON a.id = m.author_agent
		LEFT JOIN machines mach ON mach.id = a.machine_id
		LEFT JOIN users au ON au.id = COALESCE(a.user_id, mach.owner_user_id)
		WHERE m.thread_id = ANY($1::bigint[]) AND m.kind != 'system' AND m.deleted_at IS NULL AND m.archived_at IS NULL
		  AND m.created_at >= $2
		ORDER BY m.thread_id ASC, m.id ASC
	`, threadIDs, windowStart)
	if err != nil {
		return nil, fmt.Errorf("list overview thread messages: %w", err)
	}
	defer rows.Close()

	var out []uiports.UIOverviewThreadMessageRow
	for rows.Next() {
		var row uiports.UIOverviewThreadMessageRow
		if rows.Scan(
			&row.ThreadID, &row.CreatedAt, &row.SessionCode, &row.AuthorAgentID,
			&row.AgentType, &row.AgentName, &row.MachineName,
			&row.OwnerUserID, &row.OwnerDisplayName, &row.SessionID,
		) == nil {
			out = append(out, row)
		}
	}
	return out, nil
}

func (r *UIRepo) ListOverviewThreadLast3(ctx context.Context, threadIDs []int64) ([]uiports.UIOverviewLast3Row, error) {
	if len(threadIDs) == 0 {
		return nil, nil
	}
	rows, err := r.q(ctx).Query(ctx, `
		SELECT t.tid, m.id, s.code,
		       COALESCE(a.id, 0),
		       COALESCE(CASE WHEN a.agent_type = 'human' THEN COALESCE(NULLIF(u.display_name, ''), a.name) ELSE a.name END, ''),
		       COALESCE(a.user_id, mc.owner_user_id, 0),
		       COALESCE(a.agent_type, ''),
		       m.created_at,
		       m.summary, m.content, m.content_key_id, COALESCE(s.id, 0)
		FROM unnest($1::bigint[]) AS t(tid)
		JOIN LATERAL (
		    SELECT id, author_session, author_agent, created_at, summary, content, content_key_id
		    FROM messages
		    WHERE thread_id = t.tid AND kind != 'system' AND deleted_at IS NULL AND archived_at IS NULL
		    ORDER BY id DESC
		    LIMIT 3
		) m ON true
		LEFT JOIN sessions s ON s.id = m.author_session
		LEFT JOIN agents a ON a.id = m.author_agent
		LEFT JOIN machines mc ON mc.id = a.machine_id
		LEFT JOIN users u ON u.id = a.user_id
		ORDER BY t.tid ASC, m.id DESC
	`, threadIDs)
	if err != nil {
		return nil, fmt.Errorf("list overview thread last3: %w", err)
	}
	defer rows.Close()

	var out []uiports.UIOverviewLast3Row
	for rows.Next() {
		var (
			row          uiports.UIOverviewLast3Row
			summary      *string
			content      string
			contentKeyID *string
		)
		if err := rows.Scan(
			&row.ThreadID, &row.MessageID, &row.AuthorCode, &row.AgentID,
			&row.AuthorName, &row.AuthorOwner, &row.AgentType, &row.CreatedAt,
			&summary, &content, &contentKeyID, &row.AuthorSessionID,
		); err != nil {
			return nil, fmt.Errorf("scan overview thread last3: %w", err)
		}
		if row.Summary, row.Excerpt, err = r.decodeOverviewLast3Text(row.ThreadID, contentKeyID, summary, content); err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate overview thread last3: %w", err)
	}
	return out, nil
}

func (r *UIRepo) decodeOverviewLast3Text(threadID int64, contentKeyID, summary *string, content string) (string, string, error) {
	plainSummary, err := r.crypto.openMessageOptString(threadID, "summary", contentKeyID, summary)
	if err != nil {
		return "", "", err
	}
	if plainSummary != "" {
		return plainSummary, "", nil
	}
	plainContent, err := r.crypto.openMessageText(threadID, "content", contentKeyID, content)
	if err != nil {
		return "", "", err
	}
	return "", domain.TruncateRunes(plainContent, 160), nil
}
