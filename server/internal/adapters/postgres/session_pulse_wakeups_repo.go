package postgres

import (
	"context"
	"fmt"

	"odea/server/internal/domain"
	sessionports "odea/server/internal/ports/session"
)

var _ sessionports.SessionPulseWakeupRepository = (*SessionRepo)(nil)

func (r *SessionRepo) ListPulseScheduledWakeups(ctx context.Context, actor domain.Actor, threadIDs []int64) ([]sessionports.PulseScheduledWakeupRow, error) {
	if len(threadIDs) == 0 {
		return nil, nil
	}
	if actor.Kind != domain.ActorSession && actor.Kind != domain.ActorOperator {
		return nil, nil
	}
	if actor.UserID <= 0 {
		return nil, nil
	}
	if actor.Kind == domain.ActorSession && (actor.AgentID <= 0 || actor.SessionID <= 0) {
		return nil, nil
	}
	isOperator := actor.Kind == domain.ActorOperator
	q := QuerierFromContext(ctx, r.pool)
	const participantExists = `EXISTS (
		SELECT 1
		FROM thread_participants tp
		WHERE tp.thread_id = t.id
		  AND tp.agent_id = $3
		  AND (tp.session_id IS NULL OR tp.session_id = $4)
	)`
	query := `
		SELECT w.thread_id, t.subject, t.content_key_id,
		       w.number,
		       CASE WHEN $2::boolean OR ` + participantExists + ` THEN w.body ELSE '' END,
		       w.content_key_id,
		       ($2::boolean OR ` + participantExists + `) AS can_read_body,
		       w.first_fire_at, w.interval_seconds, COALESCE(w.days, ''), w.ends_at, w.next_fire_at,
		       COALESCE(a.id, 0), COALESCE(a.name, ''), COALESCE(m.name, ''), COALESCE(a.agent_type, ''),
		       COALESCE(a.user_id, m.owner_user_id, 0),
		       COALESCE(NULLIF(ou.display_name, ''), ou.login, ''),
		       (COALESCE(paused.wakeups_paused, FALSE) OR w.paused_at IS NOT NULL OR ` + wakeupBlockedByPausedCrewSQL("w") + `)
		FROM wakeups w
		JOIN threads t ON t.id = w.thread_id
		LEFT JOIN agents a ON a.id = w.set_by_agent
		LEFT JOIN machines m ON m.id = a.machine_id
		LEFT JOIN users ou ON ou.id = m.owner_user_id
		LEFT JOIN users paused ON paused.id = ` + wakeupOwnerUserIDSQL + `
		WHERE w.state = 'active'
		  AND t.state = 'open'
		  AND w.thread_id = ANY($1::bigint[])
		ORDER BY w.next_fire_at ASC NULLS LAST, w.thread_id ASC, w.number ASC`

	rows, err := q.Query(ctx, query, threadIDs, isOperator, actor.AgentID, actor.SessionID)
	if err != nil {
		return nil, fmt.Errorf("list pulse scheduled wakeups: %w", err)
	}
	defer rows.Close()

	var out []sessionports.PulseScheduledWakeupRow
	for rows.Next() {
		var (
			row         sessionports.PulseScheduledWakeupRow
			threadKeyID *string
			wakeupKeyID *string
		)
		if err := rows.Scan(
			&row.ThreadID, &row.ThreadSubject, &threadKeyID,
			&row.Number, &row.Body, &wakeupKeyID, &row.CanReadBody,
			&row.FirstFireAt, &row.IntervalSec, &row.Days, &row.EndsAt, &row.NextFireAt,
			&row.SetByAgentID, &row.SetByName, &row.SetByMachine, &row.SetByType,
			&row.SetByOwnerID, &row.SetByOwner, &row.Paused,
		); err != nil {
			return nil, fmt.Errorf("scan pulse scheduled wakeup: %w", err)
		}
		if row.ThreadSubject, err = r.crypto.readThreadText(row.ThreadID, "subject", threadKeyID, row.ThreadSubject); err != nil {
			return nil, fmt.Errorf("open thread %d subject for pulse wakeup: %w", row.ThreadID, err)
		}
		if row.CanReadBody {
			if row.Body, err = r.crypto.readContentText(domain.ThreadContentScope("wakeups", "body", row.ThreadID), wakeupKeyID, row.Body); err != nil {
				return nil, fmt.Errorf("open thread %d wakeup %d body: %w", row.ThreadID, row.Number, err)
			}
		} else {
			row.Body = ""
		}
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate pulse scheduled wakeups: %w", err)
	}
	return out, nil
}
