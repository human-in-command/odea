package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"odea/server/internal/domain"
	messagingports "odea/server/internal/ports/messaging"
)

var (
	_ messagingports.ThreadDetailDataRepository = (*MessagingRepo)(nil)
	_ messagingports.ThreadListViewerRepository = (*MessagingRepo)(nil)
	_ messagingports.ThreadListStatsRepository  = (*MessagingRepo)(nil)
	_ messagingports.ThreadListBundleRepository = (*MessagingRepo)(nil)
)

func (r *MessagingRepo) GetUserDisplayNameOrLogin(ctx context.Context, userID int64) (string, error) {
	var name string
	err := QuerierFromContext(ctx, r.pool).QueryRow(ctx, `
				SELECT COALESCE(display_name, login) FROM users WHERE id = $1
			`, userID).Scan(&name)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", nil
		}
		return "", fmt.Errorf("load user %d display name: %w", userID, err)
	}
	return name, nil
}

func (r *MessagingRepo) GetDetailHumanAgentID(ctx context.Context, userID int64) (int64, error) {
	var humanAgentID int64
	err := QuerierFromContext(ctx, r.pool).QueryRow(ctx, `
				SELECT id FROM agents WHERE user_id = $1 AND agent_type = 'human' ORDER BY id ASC LIMIT 1
			`, userID).Scan(&humanAgentID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return 0, nil
		}
		return 0, fmt.Errorf("load detail human agent for user %d: %w", userID, err)
	}
	return humanAgentID, nil
}

func (r *MessagingRepo) GetHumanAgentIDForUser(ctx context.Context, userID int64) (int64, error) {
	var humanAgentID int64
	err := QuerierFromContext(ctx, r.pool).QueryRow(ctx, `
		SELECT id FROM agents
		WHERE user_id = $1 AND agent_type = 'human'
		ORDER BY id ASC LIMIT 1
	`, userID).Scan(&humanAgentID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return 0, nil
		}
		return 0, fmt.Errorf("load human agent for user %d: %w", userID, err)
	}
	return humanAgentID, nil
}

func (r *MessagingRepo) ListRepoColors(ctx context.Context, userID int64) ([]messagingports.RepoColorRow, error) {
	rows, err := QuerierFromContext(ctx, r.pool).Query(ctx, `
				SELECT repo, slot, color FROM repo_colors WHERE owner_user_id = $1 ORDER BY repo ASC
			`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []messagingports.RepoColorRow
	for rows.Next() {
		var row messagingports.RepoColorRow
		if err := rows.Scan(&row.Repo, &row.Slot, &row.Color); err == nil {
			out = append(out, row)
		}
	}
	return out, nil
}

func (r *MessagingRepo) ListThreadGuestsRaw(ctx context.Context, threadID int64) ([]messagingports.ThreadGuestRaw, error) {
	rows, err := QuerierFromContext(ctx, r.pool).Query(ctx, `
			SELECT name,
			       revoked_at IS NOT NULL,
			       expires_at <= now(),
			       activated_at IS NOT NULL,
			       expires_at, activated_at, last_seen_at, previous_call_at,
			       include_history,
			       COALESCE(read_up_to, 0),
			       COALESCE(permissions, 'read_write')
			FROM gateways
			WHERE thread_id = $1 AND revoked_at IS NULL
			ORDER BY id ASC
		`, threadID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []messagingports.ThreadGuestRaw
	for rows.Next() {
		var (
			row                         messagingports.ThreadGuestRaw
			revoked, expired, activated bool
			includeHistory              bool
		)
		if err := rows.Scan(&row.Name, &revoked, &expired, &activated, &row.ExpiresAt, &row.ActivatedAt, &row.SeenAt, &row.PrevCallAt, &includeHistory, &row.ReadUpto, &row.Perms); err != nil {
			continue
		}
		row.State = string(domain.GatewayStateOf(revoked, expired, activated))
		row.Hist = domain.GatewayHistoryWord(includeHistory)
		out = append(out, row)
	}
	return out, nil
}

func (r *MessagingRepo) ListHibernatedHandoffs(ctx context.Context, sessionIDs []int64) ([]messagingports.HibernatedHandoffRaw, error) {
	rows, err := QuerierFromContext(ctx, r.pool).Query(ctx, `
			SELECT DISTINCT ON (h.session_id) h.session_id, h.id, h.state,
			       h.handoff_note, h.content_key_id, `+handoffOwnerUserIDSQL("h")+`,
			       h.trigger_kind
			FROM handoffs h
			WHERE h.session_id = ANY($1::bigint[]) AND h.state = 'hibernated'
			ORDER BY h.session_id, h.id DESC
		`, sessionIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []messagingports.HibernatedHandoffRaw
	for rows.Next() {
		var (
			row         messagingports.HibernatedHandoffRaw
			handoffNote *string
			keyID       *string
			ownerUserID int64
		)
		if rows.Scan(&row.SessionID, &row.ID, &row.State, &handoffNote, &keyID, &ownerUserID, &row.Trigger) == nil {
			plainNote, err := r.crypto.openHandoffOptText(ownerUserID, "handoff_note", keyID, handoffNote)
			if err != nil {
				return nil, fmt.Errorf("open hibernated handoff %d note: %w", row.ID, err)
			}
			row.HasNote = plainNote != nil && *plainNote != ""
			out = append(out, row)
		}
	}
	return out, nil
}

func (r *MessagingRepo) ListThreadVisibleToNames(ctx context.Context, threadID int64) ([]string, error) {
	rows, err := QuerierFromContext(ctx, r.pool).Query(ctx, `
			SELECT DISTINCT COALESCE(NULLIF(u.display_name, ''), u.login)
			FROM users u
			WHERE u.id IN (
				SELECT a.user_id
				FROM thread_participants tp
				JOIN agents a ON a.id = tp.agent_id
				WHERE tp.thread_id = $1 AND a.agent_type = 'human' AND a.user_id IS NOT NULL
				UNION
				SELECT m.owner_user_id
				FROM thread_participants tp
				JOIN agents a ON a.id = tp.agent_id
				JOIN machines m ON m.id = a.machine_id
				JOIN threads t ON t.id = tp.thread_id
				JOIN availabilities av ON av.agent_id = a.id
				                       AND av.team_id = t.team_id
				                       AND av.liaison_session_id = tp.session_id
				                       AND av.revoked_at IS NULL
				                       AND (av.expires_at IS NULL OR av.expires_at > now())
				JOIN team_members tm ON tm.team_id = t.team_id AND tm.user_id = m.owner_user_id
				WHERE tp.thread_id = $1
				  AND a.agent_type <> 'human'
				  AND tp.session_id IS NOT NULL
			)
			ORDER BY 1 ASC
		`, threadID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	names := make([]string, 0)
	for rows.Next() {
		var nm string
		if rows.Scan(&nm) == nil && nm != "" {
			names = append(names, nm)
		}
	}
	return names, nil
}

func (r *MessagingRepo) ListThreadPinsForUser(ctx context.Context, userID int64, threadIDs []int64) ([]messagingports.ThreadPinRow, error) {
	rows, err := QuerierFromContext(ctx, r.pool).Query(ctx, `
		SELECT thread_id, kind, note, content_key_id, pinned_at
		FROM thread_pins
		WHERE user_id = $1 AND thread_id = ANY($2::bigint[])
	`, userID, threadIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []messagingports.ThreadPinRow
	for rows.Next() {
		var (
			row   messagingports.ThreadPinRow
			keyID *string
		)
		if err := rows.Scan(&row.ThreadID, &row.Kind, &row.Note, &keyID, &row.PinnedAt); err != nil {
			continue
		}
		if row.Note, err = r.crypto.readOptionalContentTextPtr(domain.ThreadContentScope("thread_pins", "note", row.ThreadID), keyID, row.Note); err != nil {
			return nil, fmt.Errorf("open thread %d pin note: %w", row.ThreadID, err)
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

// ThreadMessageCountsSQL counts the visible messages of the given threads by author
// agent, system messages under 0. It is served by ix_messages_thread_authors alone (000085).
const ThreadMessageCountsSQL = `
		SELECT thread_id,
		       CASE WHEN author_agent IS NOT NULL AND kind != 'system' THEN author_agent ELSE 0 END,
		       COUNT(*)
		FROM messages
		WHERE thread_id = ANY($1::bigint[]) AND deleted_at IS NULL AND archived_at IS NULL
		GROUP BY 1, 2
	`

func (r *MessagingRepo) ListThreadMessageCounts(ctx context.Context, threadIDs []int64) ([]messagingports.ThreadMessageCountRow, error) {
	rows, err := QuerierFromContext(ctx, r.pool).Query(ctx, ThreadMessageCountsSQL, threadIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []messagingports.ThreadMessageCountRow
	for rows.Next() {
		var row messagingports.ThreadMessageCountRow
		if err := rows.Scan(&row.ThreadID, &row.AuthorAgentID, &row.Count); err == nil {
			out = append(out, row)
		}
	}
	return out, nil
}

func (r *MessagingRepo) ListThreadOpenRequestCounts(ctx context.Context, threadIDs []int64) ([]messagingports.ThreadCountRow, error) {
	rows, err := QuerierFromContext(ctx, r.pool).Query(ctx, `
		SELECT m.thread_id, COUNT(DISTINCT m.id)
		FROM messages m
		JOIN request_statuses rs ON rs.message_id = m.id
		WHERE m.thread_id = ANY($1::bigint[])
		  AND m.kind = 'request'
		  AND m.deleted_at IS NULL
		  AND m.withdrawn_at IS NULL
		  AND `+openRequestRowSQL("m", "rs")+`
		GROUP BY m.thread_id
	`, threadIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []messagingports.ThreadCountRow
	for rows.Next() {
		var row messagingports.ThreadCountRow
		if err := rows.Scan(&row.ThreadID, &row.Count); err == nil {
			out = append(out, row)
		}
	}
	return out, nil
}

func (r *MessagingRepo) ListThreadLastMessagesRaw(ctx context.Context, threadIDs []int64, viewerUserID int64) ([]messagingports.ThreadLastMessageRaw, error) {
	rows, err := QuerierFromContext(ctx, r.pool).Query(ctx, `
		SELECT t.tid, m.id, m.kind, m.author_agent,
		       COALESCE(a.agent_type, ''), COALESCE(a.user_id, mach.owner_user_id, 0),
		       COALESCE(a.name, ''), COALESCE(mach.name, ''),
		       COALESCE($2::bigint > 0 AND COALESCE(a.user_id, mach.owner_user_id) IS NOT NULL AND COALESCE(a.user_id, mach.owner_user_id) <> $2, FALSE)
		FROM unnest($1::bigint[]) AS t(tid)
		JOIN LATERAL (
		    SELECT id, kind, author_agent
		    FROM messages
		    WHERE thread_id = t.tid
		      AND deleted_at IS NULL
		      AND archived_at IS NULL
		      AND NOT (
		          kind = 'system'
		          AND event = 'goal'
		          AND event_data->>'confirmed' = 'true'
		      )
		    ORDER BY id DESC
		    LIMIT 1
		) m ON true
		LEFT JOIN agents a ON a.id = m.author_agent
		LEFT JOIN machines mach ON mach.id = a.machine_id
	`, threadIDs, viewerUserID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []messagingports.ThreadLastMessageRaw
	for rows.Next() {
		var (
			row           messagingports.ThreadLastMessageRaw
			name, machine string
			hidden        bool
		)
		if err := rows.Scan(&row.ThreadID, &row.MessageID, &row.Kind, &row.AgentID, &row.AgentType, &row.OwnerID, &name, &machine, &hidden); err != nil {
			continue
		}
		row.Author = lastMessageAuthor(row.AgentID, name, row.AgentType, machine, hidden)
		out = append(out, row)
	}
	return out, nil
}

func (r *MessagingRepo) ListThreadGoalMessageCounts(ctx context.Context, threadIDs []int64, sinceAts []time.Time) ([]messagingports.ThreadCountRow, error) {
	rows, err := QuerierFromContext(ctx, r.pool).Query(ctx, `
			SELECT g.tid, COUNT(m.id)::int
			FROM unnest($1::bigint[], $2::timestamptz[]) AS g(tid, since_at)
			LEFT JOIN messages m
			  ON m.thread_id = g.tid
			 AND m.created_at > g.since_at
			 AND m.kind <> 'system'
			 AND m.deleted_at IS NULL
			 AND m.archived_at IS NULL
			GROUP BY g.tid
		`, threadIDs, sinceAts)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []messagingports.ThreadCountRow
	for rows.Next() {
		var row messagingports.ThreadCountRow
		if err := rows.Scan(&row.ThreadID, &row.Count); err == nil {
			out = append(out, row)
		}
	}
	return out, nil
}

func (r *MessagingRepo) ListThreadNextWakeupsRaw(ctx context.Context, threadIDs []int64) ([]messagingports.ThreadNextWakeupRaw, error) {
	rows, err := QuerierFromContext(ctx, r.pool).Query(ctx, `
		SELECT DISTINCT ON (thread_id) thread_id, next_fire_at, body, content_key_id,
		       (interval_seconds IS NOT NULL OR days IS NOT NULL) AS recurring
		FROM wakeups
		WHERE thread_id = ANY($1::bigint[]) AND state = 'active' AND next_fire_at IS NOT NULL
		ORDER BY thread_id, next_fire_at ASC
	`, threadIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []messagingports.ThreadNextWakeupRaw
	for rows.Next() {
		var (
			row   messagingports.ThreadNextWakeupRaw
			keyID *string
		)
		if err := rows.Scan(&row.ThreadID, &row.NextFireAt, &row.Body, &keyID, &row.Recurring); err != nil {
			continue
		}
		if row.Body, err = r.crypto.readContentText(domain.ThreadContentScope("wakeups", "body", row.ThreadID), keyID, row.Body); err != nil {
			return nil, fmt.Errorf("open thread %d wakeup body: %w", row.ThreadID, err)
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

var threadListBundleSQL = `
	SELECT 'human_agent'::text AS row_kind,
	       0::bigint AS thread_id,
	       id AS id_val,
	       0::bigint AS id_val2,
	       0 AS int_val,
	       NULL::timestamptz AS ts_val,
	       FALSE AS bool_val,
	       NULL::bigint AS opt_id,
	       '' AS s1,
	       '' AS s2,
	       NULL::text AS opt_s,
	       NULL::text AS opt_m
	FROM (
		SELECT id
		FROM agents
		WHERE $1::bigint > 0 AND user_id = $1 AND agent_type = 'human'
		ORDER BY id ASC
		LIMIT 1
	) ha
	UNION ALL
	SELECT 'pin'::text, thread_id, 0::bigint, 0::bigint, 0, pinned_at, FALSE, NULL::bigint,
	       kind, '', note, content_key_id
	FROM thread_pins
	WHERE $1::bigint > 0 AND user_id = $1 AND thread_id = ANY($2::bigint[])
	UNION ALL
	SELECT 'msg_count'::text, thread_id,
	       CASE WHEN author_agent IS NOT NULL AND kind != 'system' THEN author_agent ELSE 0 END,
	       0::bigint, COUNT(*)::int, NULL::timestamptz, FALSE, NULL::bigint,
	       '', '', NULL::text, NULL::text
	FROM messages
	WHERE thread_id = ANY($2::bigint[]) AND deleted_at IS NULL AND archived_at IS NULL
	GROUP BY 1, 2, 3
	UNION ALL
	SELECT 'open_req'::text, m.thread_id, 0::bigint, 0::bigint, COUNT(DISTINCT m.id)::int,
	       NULL::timestamptz, FALSE, NULL::bigint, '', '', NULL::text, NULL::text
	FROM messages m
	JOIN request_statuses rs ON rs.message_id = m.id
	WHERE m.thread_id = ANY($2::bigint[])
	  AND m.kind = 'request'
	  AND m.deleted_at IS NULL
	  AND m.withdrawn_at IS NULL
	  AND ` + openRequestRowSQL("m", "rs") + `
	GROUP BY m.thread_id
	UNION ALL
	SELECT 'last_msg'::text, t.tid, m.id, COALESCE(a.user_id, mach.owner_user_id, 0),
	       0, NULL::timestamptz,
	       COALESCE($1::bigint > 0 AND COALESCE(a.user_id, mach.owner_user_id) IS NOT NULL AND COALESCE(a.user_id, mach.owner_user_id) <> $1, FALSE),
	       m.author_agent,
	       m.kind, COALESCE(a.agent_type, ''),
	       COALESCE(a.name, ''), COALESCE(mach.name, '')
	FROM unnest($2::bigint[]) AS t(tid)
	JOIN LATERAL (
		SELECT id, kind, author_agent
		FROM messages
		WHERE thread_id = t.tid
		  AND deleted_at IS NULL
		  AND archived_at IS NULL
		  AND NOT (
			  kind = 'system'
			  AND event = 'goal'
			  AND event_data->>'confirmed' = 'true'
		  )
		ORDER BY id DESC
		LIMIT 1
	) m ON true
	LEFT JOIN agents a ON a.id = m.author_agent
	LEFT JOIN machines mach ON mach.id = a.machine_id
	UNION ALL
	SELECT 'goal_count'::text, g.tid, 0::bigint, 0::bigint, COUNT(m.id)::int,
	       NULL::timestamptz, FALSE, NULL::bigint, '', '', NULL::text, NULL::text
	FROM unnest($3::bigint[], $4::timestamptz[]) AS g(tid, since_at)
	LEFT JOIN messages m
	  ON m.thread_id = g.tid
	 AND m.created_at > g.since_at
	 AND m.kind <> 'system'
	 AND m.deleted_at IS NULL
	 AND m.archived_at IS NULL
	GROUP BY g.tid
	UNION ALL
	SELECT 'next_wakeup'::text, thread_id, 0::bigint, 0::bigint, 0,
	       next_fire_at, recurring, NULL::bigint, body, '', content_key_id, NULL::text
	FROM (
		SELECT DISTINCT ON (thread_id) thread_id, next_fire_at, body, content_key_id,
		       (interval_seconds IS NOT NULL OR days IS NOT NULL) AS recurring
		FROM wakeups
		WHERE thread_id = ANY($2::bigint[]) AND state = 'active' AND next_fire_at IS NOT NULL
		ORDER BY thread_id, next_fire_at ASC
	) nw
`

func (r *MessagingRepo) LoadThreadListBundle(ctx context.Context, in messagingports.ThreadListBundleInput) (messagingports.ThreadListBundle, error) {
	var out messagingports.ThreadListBundle
	threadIDs := in.ThreadIDs
	if threadIDs == nil {
		threadIDs = []int64{}
	}
	goalIDs := in.GoalThreadIDs
	if goalIDs == nil {
		goalIDs = []int64{}
	}
	goalAts := in.GoalSinceAts
	if goalAts == nil {
		goalAts = []time.Time{}
	}
	rows, err := QuerierFromContext(ctx, r.pool).Query(ctx, threadListBundleSQL, in.ViewerUserID, threadIDs, goalIDs, goalAts)
	if err != nil {
		return out, err
	}
	defer rows.Close()

	for rows.Next() {
		if err := r.scanThreadListBundleRow(rows, &out); err != nil {
			return out, err
		}
	}
	return out, rows.Err()
}

func (r *MessagingRepo) scanThreadListBundleRow(rows pgx.Rows, out *messagingports.ThreadListBundle) error {
	var (
		kind          string
		threadID, id1 int64
		id2           int64
		intVal        int
		tsVal         *time.Time
		boolVal       bool
		optID         *int64
		s1, s2        string
		optS, optM    *string
	)
	if err := rows.Scan(&kind, &threadID, &id1, &id2, &intVal, &tsVal, &boolVal, &optID, &s1, &s2, &optS, &optM); err != nil {
		return nil
	}
	switch kind {
	case "human_agent":
		out.HumanAgentID = id1
	case "pin":
		if tsVal != nil {
			note, err := r.crypto.readOptionalContentTextPtr(domain.ThreadContentScope("thread_pins", "note", threadID), optM, optS)
			if err != nil {
				return fmt.Errorf("open thread %d pin note: %w", threadID, err)
			}
			out.Pins = append(out.Pins, messagingports.ThreadPinRow{ThreadID: threadID, Kind: s1, Note: note, PinnedAt: *tsVal})
		}
	case "msg_count":
		out.MessageCounts = append(out.MessageCounts, messagingports.ThreadMessageCountRow{ThreadID: threadID, AuthorAgentID: id1, Count: intVal})
	case "open_req":
		out.OpenRequestCounts = append(out.OpenRequestCounts, messagingports.ThreadCountRow{ThreadID: threadID, Count: intVal})
	case "last_msg":
		out.LastMessages = append(out.LastMessages, messagingports.ThreadLastMessageRaw{
			ThreadID: threadID, MessageID: id1, Kind: s1, AgentID: optID, AgentType: s2, OwnerID: id2,
			Author: lastMessageAuthor(optID, derefString(optS), s2, derefString(optM), boolVal),
		})
	case "goal_count":
		out.GoalMessageCounts = append(out.GoalMessageCounts, messagingports.ThreadCountRow{ThreadID: threadID, Count: intVal})
	case "next_wakeup":
		if tsVal != nil {
			body, err := r.crypto.readContentText(domain.ThreadContentScope("wakeups", "body", threadID), optS, s1)
			if err != nil {
				return fmt.Errorf("open thread %d wakeup body: %w", threadID, err)
			}
			out.NextWakeups = append(out.NextWakeups, messagingports.ThreadNextWakeupRaw{
				ThreadID: threadID, NextFireAt: *tsVal, Body: body, Recurring: boolVal,
			})
		}
	}
	return nil
}

func (r *MessagingRepo) ListThreadTakeovers(ctx context.Context, userID, threadID int64, sessionIDs []int64) ([]domain.SessionTakeover, error) {
	return listTakeoverChains(ctx, QuerierFromContext(ctx, r.pool), userID, `
		SELECT unnest($2::bigint[])
		UNION
		SELECT author_session FROM messages WHERE thread_id = $3`, sessionIDs, threadID)
}

func (r *MessagingRepo) ListThreadShades(ctx context.Context, userID, threadID int64, sessionIDs []int64) (map[string]int, error) {
	return listShades(ctx, QuerierFromContext(ctx, r.pool), userID, `
		SELECT unnest($2::bigint[])
		UNION
		SELECT author_session FROM messages WHERE thread_id = $3`, sessionIDs, threadID)
}

func lastMessageAuthor(agentID *int64, name, agentType, machine string, hidden bool) *string {
	if agentID == nil {
		return nil
	}
	handle := domain.FormatViewedAgentHandle(name, machine, agentType == domain.AgentTypeHuman, hidden)
	return &handle
}

func derefString(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
