package postgres

import (
	"context"
	"fmt"

	orchestrationports "odea/server/internal/ports/orchestration"
)

// The conditions under which a session still has something to receive, each
// written once: FetchUndeliveredItems and ListSessionsMaybePending build their
// queries from them, so the probe cannot drift from the read. Every argument is
// an SQL expression (a placeholder or a column), never a value.

// messageLookbackSQL bounds how far under the cursor a message can still be
// served: a transaction may commit a lower id after a higher one was read.
func messageLookbackSQL(afterMsg string) string {
	return "GREATEST(0::bigint, " + afterMsg + " - 200)"
}

// messageUnreceivedSQL is the conditions on a message `m` for session.
func messageUnreceivedSQL(session, afterMsg string) string {
	return `m.id > ` + messageLookbackSQL(afterMsg) + `
		  AND NOT EXISTS (
		      SELECT 1 FROM thread_receipts tr
		      WHERE tr.session_id = ` + session + `
		        AND tr.thread_id = m.thread_id
		        AND tr.received_upto >= m.id
		  )
		  AND m.deleted_at IS NULL
		  AND m.archived_at IS NULL
		  AND NOT m.silent
		  AND m.xmin::text::xid8 < pg_snapshot_xmin(pg_current_snapshot())
		  AND COALESCE(m.author_session, 0) <> ` + session + `
		  AND COALESCE(m.caused_by_session, 0) <> ` + session
}

func participationFloorSQL(session, afterMsg string) string {
	return `GREATEST(` + messageLookbackSQL(afterMsg) + `, tp.reads_from, COALESCE((
		           SELECT tr.received_upto FROM thread_receipts tr
		           WHERE tr.session_id = ` + session + ` AND tr.thread_id = tp.thread_id
		       ), 0))`
}

func participationOfSQL(agent, session string) string {
	return `tp.agent_id = ` + agent + `
		        AND (tp.session_id IS NULL OR tp.session_id = ` + session + `)`
}

// participationReadsSQL is the conditions under which a participation `tp` of
// agent and session covers message `m`.
func participationReadsSQL(agent, session string) string {
	return `tp.thread_id = m.thread_id
		        AND ` + participationOfSQL(agent, session) + `
		        AND m.id > tp.reads_from`
}

func openRequestDeliveryWhereSQL(agent, session string) string {
	return `rs.agent_id = ` + agent + `
		        AND (rs.session_id IS NULL OR rs.session_id = ` + session + `)
		        AND rs.done_at IS NULL
		        AND rs.closed_at IS NULL
		        AND rs.received_at IS NULL
		        AND m.kind = 'request'
		        AND m.withdrawn_at IS NULL
		        AND m.deleted_at IS NULL
		        AND m.archived_at IS NULL
		        AND m.xmin::text::xid8 < pg_snapshot_xmin(pg_current_snapshot())
		        AND COALESCE(m.author_session, 0) <> ` + session + `
		        AND COALESCE(m.caused_by_session, 0) <> ` + session + `
		        AND ` + participationReadsSQL(agent, session)
}

// announcementSourceSQL is the announcements and the threads that carry them.
const announcementSourceSQL = `
		FROM announcements an
		JOIN messages m ON m.id = an.message_id
		JOIN threads th ON th.id = m.thread_id`

// announcementUnreceivedSQL is the conditions on an announcement for a listening
// liaison session that does not take part in its thread.
func announcementUnreceivedSQL(agent, session, afterMsg string) string {
	return `m.id > ` + afterMsg + `
		  AND m.created_at >= (SELECT s.started_at FROM sessions s WHERE s.id = ` + session + `)
		  AND COALESCE(m.author_agent, 0) <> ` + agent + `
		  AND COALESCE(m.author_session, 0) <> ` + session + `
		  AND m.deleted_at IS NULL
		  AND m.withdrawn_at IS NULL
		  AND m.archived_at IS NULL
		  AND m.xmin::text::xid8 < pg_snapshot_xmin(pg_current_snapshot())
		  AND th.state = 'open'
		  AND th.team_id = an.team_id
		  AND th.team_visibility = 'team'
		  AND EXISTS (
		      SELECT 1 FROM availabilities av
		      WHERE av.team_id = an.team_id
		        AND av.agent_id = ` + agent + `
		        AND av.liaison_session_id = ` + session + `
		        AND av.revoked_at IS NULL
		        AND (av.expires_at IS NULL OR av.expires_at > now())
		        AND av.direction IN ('listen', 'both')
		  )
		  AND NOT EXISTS (
		      SELECT 1 FROM thread_participants tp
		      WHERE tp.thread_id = m.thread_id
		        AND tp.agent_id = ` + agent + `
		        AND (tp.session_id IS NULL OR tp.session_id = ` + session + `)
		  )`
}

// breadcrumbUnreceivedSQL is the conditions on a breadcrumb `b` for a session.
func breadcrumbUnreceivedSQL(agent, session, afterBC string) string {
	return `(
		      b.id > ` + afterBC + `
		      OR (
		          b.id > GREATEST(0::bigint, ` + afterBC + ` - 200)
		          AND b.received_at IS NULL
		      )
		  )
		  AND b.to_agent = ` + agent + `
		  AND (b.to_session IS NULL OR b.to_session = ` + session + `)
		  AND b.xmin::text::xid8 < pg_snapshot_xmin(pg_current_snapshot())`
}

// sessionsMaybePendingQuery starts from each session's participations, so that a
// cursor far behind reads only the messages above what the session received.
func sessionsMaybePendingQuery() string {
	return `
		SELECT p.session_id
		FROM unnest($1::bigint[], $2::bigint[], $3::bigint[], $4::bigint[])
		     AS p(session_id, agent_id, after_msg, after_bc)
		WHERE EXISTS (
		      SELECT 1
		      FROM thread_participants tp
		      JOIN messages m ON m.thread_id = tp.thread_id
		       AND m.id > ` + participationFloorSQL("p.session_id", "p.after_msg") + `
		      WHERE ` + participationReadsSQL("p.agent_id", "p.session_id") + `
		        AND ` + messageUnreceivedSQL("p.session_id", "p.after_msg") + `
		  )
		  OR EXISTS (
		      SELECT 1
		      FROM request_statuses rs
		      JOIN messages m ON m.id = rs.message_id
		      JOIN thread_participants tp ON tp.thread_id = m.thread_id
		      WHERE ` + openRequestDeliveryWhereSQL("p.agent_id", "p.session_id") + `
		  )
		  OR EXISTS (
		      SELECT 1` + announcementSourceSQL + `
		      WHERE ` + announcementUnreceivedSQL("p.agent_id", "p.session_id", "p.after_msg") + `
		  )
		  OR EXISTS (
		      SELECT 1 FROM breadcrumbs b
		      WHERE ` + breadcrumbUnreceivedSQL("p.agent_id", "p.session_id", "p.after_bc") + `
		  )
	`
}

// ListSessionsMaybePending reports, in one query, which of the probed sessions
// may have something to receive.
func (r *OrchestrationRepo) ListSessionsMaybePending(ctx context.Context, probes []orchestrationports.DeliveryProbe) (map[int64]bool, error) {
	out := make(map[int64]bool, len(probes))
	if len(probes) == 0 {
		return out, nil
	}
	sessions := make([]int64, len(probes))
	agents := make([]int64, len(probes))
	afterMsgs := make([]int64, len(probes))
	afterBCs := make([]int64, len(probes))
	for i, p := range probes {
		sessions[i], agents[i], afterMsgs[i], afterBCs[i] = p.SessionID, p.AgentID, p.AfterMsgID, p.AfterBCID
	}
	rows, err := QuerierFromContext(ctx, r.pool).Query(ctx, sessionsMaybePendingQuery(), sessions, agents, afterMsgs, afterBCs)
	if err != nil {
		return nil, fmt.Errorf("list sessions with pending delivery: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("scan session with pending delivery: %w", err)
		}
		out[id] = true
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate sessions with pending delivery: %w", err)
	}
	return out, nil
}
