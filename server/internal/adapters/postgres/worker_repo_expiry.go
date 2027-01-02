package postgres

import (
	"context"
	"fmt"
	"time"

	"odea/server/internal/domain"
	workerports "odea/server/internal/ports/worker"
	"odea/shared/apiv3"
)

var _ workerports.SessionExpiryRepository = (*WorkerRepo)(nil)

func (r *WorkerRepo) ExpireIdleSessions(
	ctx context.Context,
	defaultCutoff time.Time,
	byAdapter map[string]time.Time,
	now time.Time,
) ([]workerports.ExpiredSession, error) {
	q := QuerierFromContext(ctx, r.pool)

	maxCutoff := defaultCutoff
	for _, c := range byAdapter {
		if c.After(maxCutoff) {
			maxCutoff = c
		}
	}

	rows, err := q.Query(ctx, `
		SELECT s.id, a.id, a.name, m.name, s.code, COALESCE(s.role, ''), s.adapter, s.last_seen_at
		FROM sessions s
		JOIN agents a ON a.id = s.agent_id
		JOIN machines m ON m.id = a.machine_id
		WHERE s.ended_at IS NULL
		  AND s.last_seen_at <= $1
		ORDER BY s.id ASC
	`, maxCutoff)
	if err != nil {
		return nil, fmt.Errorf("query idle sessions: %w", err)
	}

	type candidate struct {
		sess       workerports.ExpiredSession
		adapter    string
		lastSeenAt time.Time
	}
	var cands []candidate
	for rows.Next() {
		var c candidate
		if err := rows.Scan(
			&c.sess.SessionID, &c.sess.AgentID, &c.sess.AgentName,
			&c.sess.MachineName, &c.sess.Code, &c.sess.Role,
			&c.adapter, &c.lastSeenAt,
		); err != nil {
			rows.Close()
			return nil, fmt.Errorf("scan idle session: %w", err)
		}
		cands = append(cands, c)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	var expired []workerports.ExpiredSession
	for _, c := range cands {
		cutoff := defaultCutoff
		if custom, ok := byAdapter[c.adapter]; ok {
			cutoff = custom
		}
		if c.lastSeenAt.After(cutoff) {
			continue
		}
		tag, err := q.Exec(ctx, `
			UPDATE sessions
			SET ended_at = $1, end_reason = 'expired'
			WHERE id = $2 AND ended_at IS NULL
		`, now, c.sess.SessionID)
		if err != nil {
			return nil, fmt.Errorf("expire session %d: %w", c.sess.SessionID, err)
		}
		if tag.RowsAffected() > 0 {
			if err := expirePendingEntryRequestsForSession(ctx, q, c.sess.SessionID, now); err != nil {
				return nil, err
			}
			if err := freeEndedSeats(ctx, &CrewRepo{pool: r.pool, crypto: r.crypto}, now, c.sess.SessionID); err != nil {
				return nil, err
			}
			expired = append(expired, c.sess)
		}
	}
	return expired, nil
}

func (r *WorkerRepo) RemoveExpiredSessionFromThreads(ctx context.Context, sess workerports.ExpiredSession, now time.Time) ([]int64, error) {
	q := QuerierFromContext(ctx, r.pool)
	var hibernated bool
	if err := q.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM handoffs
			WHERE session_id = $1 AND state = 'hibernated'
		)
	`, sess.SessionID).Scan(&hibernated); err != nil {
		return nil, fmt.Errorf("check hibernated handoff for expired session %d: %w", sess.SessionID, err)
	}
	if hibernated {
		// A session sleeping in a hibernated handoff keeps its open threads, creator role and mandates.
		return nil, nil
	}
	if err := closeEndedSessionRequests(ctx, q, sess.SessionID, sess.AgentID, apiv3.SessionEndExpired, now); err != nil {
		return nil, err
	}
	lineageID, handedOver, err := readEndedSessionSuccession(ctx, q, sess.SessionID)
	if err != nil {
		return nil, err
	}
	rows, err := q.Query(ctx, `
		WITH gone AS (
			DELETE FROM thread_participants
			WHERE session_id = $1
			RETURNING session_id, thread_id, reads_from, woken_by_all
		), noted AS (`+noteLeftQuietSQL("$2::timestamptz")+`)
		SELECT thread_id FROM gone
	`, sess.SessionID, now)
	if err != nil {
		return nil, fmt.Errorf("remove expired session %d from threads: %w", sess.SessionID, err)
	}
	var tids []int64
	for rows.Next() {
		var tid int64
		if err := rows.Scan(&tid); err != nil {
			rows.Close()
			return nil, fmt.Errorf("scan removed thread id: %w", err)
		}
		tids = append(tids, tid)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	unsupersededIDs, err := filterUnsupersededExpiredThreads(ctx, q, tids, sess.SessionID, lineageID, handedOver)
	if err != nil {
		return nil, err
	}
	if _, err := q.Exec(ctx, `
		UPDATE threads
		SET mandate_mode = 'floating',
		    mandate_holder = NULL,
		    mandate_since = NULL,
		    mandate_session = NULL
		WHERE mandate_session = $1
	`, sess.SessionID); err != nil {
		return nil, fmt.Errorf("lift mandate for expired session %d: %w", sess.SessionID, err)
	}
	return r.emitExpiredSessionLeftMessages(ctx, q, unsupersededIDs, sess, now)
}

func (r *WorkerRepo) emitExpiredSessionLeftMessages(ctx context.Context, querier Querier, threadIDs []int64, sess workerports.ExpiredSession, now time.Time) ([]int64, error) {
	if len(threadIDs) == 0 {
		return nil, nil
	}
	label := fmt.Sprintf("%s@%s#%s", sess.AgentName, sess.MachineName, sess.Code)
	if sess.Role != "" {
		label = fmt.Sprintf("%s (%s)", label, sess.Role)
	}
	leftEvent, data, err := domain.EncodeEventFields(domain.LeftEvent{
		AgentID:   sess.AgentID,
		Reason:    "session_expired",
		SessionID: sess.SessionID,
		Who:       label,
	})
	if err != nil {
		return nil, err
	}
	content := fmt.Sprintf("%s left the thread (session expired after inactivity).", label)
	var openTids []int64
	for _, threadID := range threadIDs {
		var state string
		if err := querier.QueryRow(ctx, `SELECT state FROM threads WHERE id = $1`, threadID).Scan(&state); err != nil {
			continue
		}
		if state != domain.ThreadStateOpen {
			continue
		}
		if _, ok, err := r.InsertSystemMessage(ctx, threadID, content, leftEvent, data, &sess.AgentID, &sess.SessionID, now); err != nil {
			return nil, err
		} else if ok {
			openTids = append(openTids, threadID)
		}
	}
	return openTids, nil
}
