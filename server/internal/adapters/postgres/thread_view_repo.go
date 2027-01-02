package postgres

import (
	"context"
	"fmt"

	"odea/server/internal/domain"
	messagingports "odea/server/internal/ports/messaging"
)

var _ messagingports.ThreadViewRepository = (*MessagingRepo)(nil)

func (r *MessagingRepo) ListAnnouncementsForMessages(ctx context.Context, msgIDs []int64) ([]messagingports.AnnouncementRow, error) {
	rows, err := QuerierFromContext(ctx, r.pool).Query(ctx, `
		SELECT a.message_id, a.team_id, COALESCE(t.name, ''),
		       at.agent_id, at.session_id, at.taken_at
		FROM announcements a
		LEFT JOIN teams t ON t.id = a.team_id
		LEFT JOIN announcement_takes at ON at.message_id = a.message_id AND at.released_at IS NULL
		WHERE a.message_id = ANY($1::bigint[])
	`, msgIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []messagingports.AnnouncementRow
	for rows.Next() {
		var row messagingports.AnnouncementRow
		if err := rows.Scan(&row.MsgID, &row.TeamID, &row.TeamName, &row.TakenByAgent, &row.TakenBySession, &row.TakenAt); err == nil {
			out = append(out, row)
		}
	}
	return out, nil
}

func (r *MessagingRepo) LookupThreadTeams(ctx context.Context, teamIDs []int64) (map[int64]messagingports.ThreadTeamMeta, error) {
	teams := make(map[int64]messagingports.ThreadTeamMeta)
	rows, err := QuerierFromContext(ctx, r.pool).Query(ctx, `
		SELECT t.id, t.name, t.organization_id, COALESCE(o.name, ''), t.context_tags
		FROM teams t
		LEFT JOIN organizations o ON o.id = t.organization_id
		WHERE t.id = ANY($1::bigint[])
	`, teamIDs)
	if err != nil {
		return teams, err
	}
	defer rows.Close()
	for rows.Next() {
		var (
			m    messagingports.ThreadTeamMeta
			tags []string
		)
		if err := rows.Scan(&m.ID, &m.Name, &m.OrgID, &m.OrgName, &tags); err == nil {
			if tags == nil {
				tags = []string{}
			}
			m.ContextTags = tags
			teams[m.ID] = m
		}
	}
	return teams, nil
}

func (r *MessagingRepo) ListThreadSessionNames(ctx context.Context, threadID int64, codes []string) (map[string]string, error) {
	rows, err := QuerierFromContext(ctx, r.pool).Query(ctx, `
		WITH RECURSIVE owners AS (
			SELECT owner_user_id AS user_id FROM threads WHERE id = $1 AND owner_user_id IS NOT NULL
			UNION
			SELECT COALESCE(a.user_id, m.owner_user_id)
			FROM thread_participants tp
			JOIN agents a ON a.id = tp.agent_id
			JOIN machines m ON m.id = a.machine_id
			WHERE tp.thread_id = $1
		), chain(ref, owner_id, session_id, depth) AS (
			SELECT a.name || '@' || m.name || '#' || s.code, m.owner_user_id, s.id, 0
			FROM sessions s
			JOIN agents a ON a.id = s.agent_id
			JOIN machines m ON m.id = a.machine_id
			WHERE `+sessionExactCodeInSQL("$2")+`
			  AND m.owner_user_id IN (SELECT user_id FROM owners)
			UNION ALL
			SELECT c.ref, c.owner_id, h.successor_session_id, c.depth + 1
			FROM chain c
			JOIN sessions s ON s.id = c.session_id AND COALESCE(btrim(s.role), '') = ''
			JOIN handoffs h ON h.session_id = c.session_id
			 AND h.state = 'done' AND h.successor_session_id IS NOT NULL
			WHERE c.depth < 20
		)
		SELECT c.ref, btrim(s.role)
		FROM chain c
		JOIN sessions s ON s.id = c.session_id
		JOIN agents a ON a.id = s.agent_id
		JOIN machines m ON m.id = a.machine_id AND m.owner_user_id = c.owner_id
		WHERE COALESCE(btrim(s.role), '') <> ''
	`, threadID, codes)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	names := map[string]string{}
	for rows.Next() {
		var ref, name string
		if rows.Scan(&ref, &name) == nil {
			names[ref] = name
		}
	}
	return names, nil
}

func (r *MessagingRepo) ListThreadWakeupsRaw(ctx context.Context, threadID int64) ([]messagingports.RawThreadWakeup, error) {
	rows, err := QuerierFromContext(ctx, r.pool).Query(ctx, `
			SELECT w.number, w.thread_id, w.body, w.content_key_id, w.state, w.first_fire_at,
			       w.interval_seconds, COALESCE(w.days, ''), w.ends_at, w.next_fire_at, w.fire_count,
			       w.last_fired_at, w.last_delivered_count, w.set_at, w.end_reason, w.finished_at,
			       w.target_seats, (w.target_lineage_id IS NOT NULL),
			       w.paused_at, w.missed_due_at,
			       COALESCE(a.id, 0),
			       COALESCE(a.name, ''),
			       COALESCE(m.name, ''),
			       COALESCE(a.agent_type, ''),
			       COALESCE(a.user_id, m.owner_user_id, 0),
			       COALESCE(NULLIF(ou.display_name, ''), ou.login, ''),
			       COALESCE(s.code, '')
			FROM wakeups w
			LEFT JOIN agents a ON a.id = w.set_by_agent
			LEFT JOIN machines m ON m.id = a.machine_id
			LEFT JOIN users ou ON ou.id = COALESCE(a.user_id, m.owner_user_id)
			LEFT JOIN sessions s ON s.id = w.set_by_session
			WHERE w.thread_id = $1
			ORDER BY w.number ASC
		`, threadID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []messagingports.RawThreadWakeup
	for rows.Next() {
		var (
			row         messagingports.RawThreadWakeup
			keyID       *string
			targetSeats []string
		)
		if err := rows.Scan(
			&row.Number, &row.ThreadID, &row.Body, &keyID, &row.State, &row.FirstAt,
			&row.IntervalSec, &row.Days, &row.EndsAt, &row.NextAt, &row.FireCount,
			&row.LastAt, &row.LastDeliveredCount, &row.SetAt, &row.EndReason, &row.FinishedAt,
			&targetSeats, &row.TargetSelf,
			&row.PausedAt, &row.MissedDueAt,
			&row.SetByAgentID, &row.SetByName, &row.SetByMachine, &row.SetByType, &row.SetByOwnerID, &row.SetByOwnerName, &row.SetBySess,
		); err != nil {
			continue
		}
		row.TargetSeats = seatKeysFromText(targetSeats)
		if row.Body, err = r.crypto.readContentText(domain.ThreadContentScope("wakeups", "body", row.ThreadID), keyID, row.Body); err != nil {
			return nil, fmt.Errorf("open thread %d wakeup %d body: %w", row.ThreadID, row.Number, err)
		}
		if row.EndReason, err = r.crypto.readOptionalContentTextPtr(domain.ThreadContentScope("wakeups", "end_reason", row.ThreadID), keyID, row.EndReason); err != nil {
			return nil, fmt.Errorf("open thread %d wakeup %d end_reason: %w", row.ThreadID, row.Number, err)
		}
		out = append(out, row)
	}
	return out, rows.Err()
}
