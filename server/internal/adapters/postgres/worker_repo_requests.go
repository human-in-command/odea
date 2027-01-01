package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
	workerports "odea/server/internal/ports/worker"
)

var _ workerports.RequestFollowupRepository = (*WorkerRepo)(nil)

const requestFollowupMigration = "000131_request_followup_reminders.sql"

const requestFollowupReleasedAtSQL = `
	SELECT applied_at FROM schema_migrations WHERE version = $1`

const claimHolderReminderSQL = `
	UPDATE request_statuses SET holder_reminded_at = $2
	WHERE id = $1 AND holder_reminded_at IS NULL
	RETURNING id`

const claimRequesterReminderSQL = `
	UPDATE request_statuses SET requester_reminded_at = $2
	WHERE id = $1 AND requester_reminded_at IS NULL
	RETURNING id`

func requestFollowupFactsSQL(sess, agent, machine string) string {
	return sess + `.id, ` + agent + `.id, COALESCE(` + machine + `.id, 0),
		` + agent + `.name || '@' || COALESCE(` + machine + `.name, '') || '#' || ` + sess + `.code,
		` + sess + `.ended_at IS NOT NULL,
		EXISTS (SELECT 1 FROM handoffs h WHERE h.session_id = ` + sess + `.id AND h.state = 'hibernated'),
		` + waitingCardSQL("card.author_session = "+sess+".id", "ca.agent_type = 'human' OR COALESCE(cm.is_interface, FALSE)")
}

func waitingCardSQL(askedBy, recipient string) string {
	return `EXISTS (
			SELECT 1 FROM messages card
			JOIN threads ct ON ct.id = card.thread_id AND ct.state = 'open' AND ct.archived_at IS NULL
			WHERE ` + askedBy + `
			  AND card.kind = 'request' AND card.answered_at IS NULL
			  AND card.withdrawn_at IS NULL AND card.deleted_at IS NULL
			  AND EXISTS (
				SELECT 1 FROM request_statuses crs
				JOIN agents ca ON ca.id = crs.agent_id
				LEFT JOIN machines cm ON cm.id = ca.machine_id
				WHERE crs.message_id = card.id AND crs.done_at IS NULL AND crs.left_at IS NULL
				  AND (` + recipient + `)
			  )
		)`
}

var requestFollowupCandidatesSQL = `
	SELECT rs.id, msg.id, msg.thread_id, msg.created_at, rs.received_at, rs.started_at, rs.eta_minutes,
	       rs.holder_reminded_at IS NOT NULL, rs.requester_reminded_at IS NOT NULL,
	       EXISTS (SELECT 1 FROM messages rp
	               WHERE rp.reply_to = msg.id AND rp.deleted_at IS NULL
	                 AND rp.withdrawn_at IS NULL AND rp.kind <> 'system'),
	       ` + requestFollowupFactsSQL("hs", "ha", "hm") + `,
	       ` + requestFollowupFactsSQL("ss", "sa", "sm") + `,
	       ra.id, COALESCE(rs2.id, 0),
	       ra.name || '@' || COALESCE(rm.name, '') || '#' || COALESCE(rs2.code, ''),
	       COALESCE(rm.id, 0)
	FROM request_statuses rs
	JOIN messages msg ON msg.id = rs.message_id
	JOIN threads t ON t.id = msg.thread_id
	JOIN sessions hs ON hs.id = rs.session_id
	JOIN agents ha ON ha.id = rs.agent_id
	LEFT JOIN machines hm ON hm.id = ha.machine_id
	JOIN agents ra ON ra.id = msg.author_agent
	LEFT JOIN sessions rs2 ON rs2.id = msg.author_session
	LEFT JOIN machines rm ON rm.id = ra.machine_id
	LEFT JOIN LATERAL (
		WITH RECURSIVE chain(sid, path, depth) AS (
			SELECT rs.session_id, ARRAY[rs.session_id], 0
			UNION ALL
			SELECT h.successor_session_id, chain.path || h.successor_session_id, chain.depth + 1
			FROM chain
			JOIN handoffs h ON h.session_id = chain.sid
			WHERE h.successor_session_id IS NOT NULL
			  AND chain.depth < 64
			  AND NOT (h.successor_session_id = ANY(chain.path))
		)
		SELECT sid FROM chain WHERE depth > 0 ORDER BY depth DESC LIMIT 1
	) succ ON TRUE
	LEFT JOIN sessions ss ON ss.id = succ.sid
	LEFT JOIN agents sa ON sa.id = ss.agent_id
	LEFT JOIN machines sm ON sm.id = sa.machine_id
	WHERE rs.done_at IS NULL AND rs.closed_at IS NULL AND rs.left_at IS NULL
	  AND rs.received_at IS NOT NULL AND rs.session_id IS NOT NULL
	  AND (rs.holder_reminded_at IS NULL OR rs.requester_reminded_at IS NULL)
	  AND msg.kind = 'request' AND msg.deleted_at IS NULL AND msg.withdrawn_at IS NULL
	  AND msg.author_agent IS NOT NULL AND msg.created_at >= $1
	  AND t.state = 'open' AND t.archived_at IS NULL
	  AND NOT (ha.agent_type = 'human' OR COALESCE(hm.is_interface, FALSE))
	  AND NOT ` + keptBySeatWaitSQL + `
	  AND NOT EXISTS (
		SELECT 1 FROM seat_holds held JOIN crews c ON c.id = held.crew_id AND c.removed_at IS NULL
		WHERE held.lineage_id = hs.lineage_id AND held.ended_at IS NULL AND held.seat_key IS NOT NULL
	  )
	ORDER BY rs.id`

func (r *WorkerRepo) RequestFollowupReleasedAt(ctx context.Context) (time.Time, error) {
	querier := QuerierFromContext(ctx, r.pool)
	var appliedAt time.Time
	if err := querier.QueryRow(ctx, requestFollowupReleasedAtSQL, requestFollowupMigration).Scan(&appliedAt); err != nil {
		return time.Time{}, fmt.Errorf("read release moment of %s: %w", requestFollowupMigration, err)
	}
	return appliedAt, nil
}

func (r *WorkerRepo) ListRequestFollowupCandidates(ctx context.Context, releasedAt time.Time) ([]workerports.RequestFollowupCandidate, error) {
	querier := QuerierFromContext(ctx, r.pool)
	rows, err := querier.Query(ctx, requestFollowupCandidatesSQL, releasedAt)
	if err != nil {
		return nil, fmt.Errorf("list request followup candidates: %w", err)
	}
	defer rows.Close()

	var out []workerports.RequestFollowupCandidate
	for rows.Next() {
		cand, err := scanRequestFollowupCandidate(rows)
		if err != nil {
			return nil, fmt.Errorf("scan request followup candidate: %w", err)
		}
		out = append(out, cand)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate request followup candidates: %w", err)
	}
	return out, nil
}

func scanRequestFollowupCandidate(row pgx.Row) (workerports.RequestFollowupCandidate, error) {
	var (
		cand               workerports.RequestFollowupCandidate
		holder             workerports.RequestFollowupSessionFacts
		successor          workerports.RequestFollowupSessionFacts
		successorSessionID *int64
		successorAgentID   *int64
		successorAddress   *string
		requesterSessionID int64
	)
	err := row.Scan(
		&cand.StatusID, &cand.MessageID, &cand.ThreadID, &cand.PostedAt, &cand.ReceivedAt, &cand.StartedAt, &cand.ETAMinutes,
		&cand.HolderReminded, &cand.RequesterReminded, &cand.Replied,
		&holder.Target.SessionID, &holder.Target.AgentID, &holder.Target.MachineID, &holder.Target.Address,
		&holder.Ended, &holder.Hibernated, &holder.HumanCardAnswered,
		&successorSessionID, &successorAgentID, &successor.Target.MachineID, &successorAddress,
		&successor.Ended, &successor.Hibernated, &successor.HumanCardAnswered,
		&cand.Requester.AgentID, &requesterSessionID, &cand.Requester.Address, &cand.Requester.MachineID,
	)
	if err != nil {
		return cand, err
	}
	cand.Holder = holder
	cand.Requester.SessionID = requesterSessionID
	if successorSessionID != nil {
		successor.Target.SessionID = *successorSessionID
		successor.Target.AgentID = derefInt64(successorAgentID)
		successor.Target.Address = derefString(successorAddress)
		cand.Successor = &successor
	}
	return cand, nil
}

func (r *WorkerRepo) ClaimRequestFollowupReminder(
	ctx context.Context, statusID int64, role domain.RequestFollowupRole, now time.Time,
) (bool, error) {
	querier := QuerierFromContext(ctx, r.pool)
	query := claimHolderReminderSQL
	if role == domain.RequestFollowupRoleRequester {
		query = claimRequesterReminderSQL
	}
	var id int64
	err := querier.QueryRow(ctx, query, statusID, now).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("claim %s reminder of request status %d: %w", role, statusID, err)
	}
	return true, nil
}

func derefInt64(v *int64) int64 {
	if v == nil {
		return 0
	}
	return *v
}
