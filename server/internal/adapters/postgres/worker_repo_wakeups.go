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

func (r *WorkerRepo) ListWakeupsOnClosedThreads(ctx context.Context) ([]workerports.WakeupRow, error) {
	querier := QuerierFromContext(ctx, r.pool)
	rows, err := querier.Query(ctx, `
		SELECT w.id, w.thread_id, w.number, w.body, w.content_key_id, w.first_fire_at,
		       w.interval_seconds, COALESCE(w.days, ''), w.ends_at, w.next_fire_at,
		       w.fire_count, COALESCE(w.set_by_agent, 0), w.set_by_session,
		       COALESCE(a.name, ''), COALESCE(m.name, ''), COALESCE(a.agent_type, ''),
		       t.state, t.scope, t.owner_user_id, t.team_id,
		       w.target_crew_id, w.target_seats, w.target_lineage_id
		FROM wakeups w
		JOIN threads t ON t.id = w.thread_id
		LEFT JOIN agents a ON a.id = w.set_by_agent
		LEFT JOIN machines m ON m.id = a.machine_id
		WHERE w.state = 'active' AND t.state <> 'open'
		ORDER BY w.id ASC
	`)
	if err != nil {
		return nil, fmt.Errorf("list wakeups on closed threads: %w", err)
	}
	defer rows.Close()
	return r.scanWorkerWakeupRows(rows)
}

func (r *WorkerRepo) ClaimDueWakeups(ctx context.Context, now time.Time, limit int) ([]workerports.WakeupRow, error) {
	querier := QuerierFromContext(ctx, r.pool)
	if limit <= 0 {
		limit = 100
	}
	rows, err := querier.Query(ctx, `
		SELECT w.id, w.thread_id, w.number, w.body, w.content_key_id, w.first_fire_at,
		       w.interval_seconds, COALESCE(w.days, ''), w.ends_at, w.next_fire_at,
		       w.fire_count, COALESCE(w.set_by_agent, 0), w.set_by_session,
		       COALESCE(a.name, ''), COALESCE(m.name, ''), COALESCE(a.agent_type, ''),
		       t.state, t.scope, t.owner_user_id, t.team_id,
		       w.target_crew_id, w.target_seats, w.target_lineage_id
		FROM wakeups w
		JOIN threads t ON t.id = w.thread_id
		LEFT JOIN agents a ON a.id = w.set_by_agent
		LEFT JOIN machines m ON m.id = a.machine_id
		LEFT JOIN users u ON u.id = `+wakeupOwnerUserIDSQL+`
		WHERE w.state = 'active'
		  AND w.next_fire_at <= $1
		  AND w.paused_at IS NULL
		  AND NOT COALESCE(u.wakeups_paused, FALSE)
		  AND NOT `+wakeupBlockedByPausedCrewSQL("w")+`
		ORDER BY w.next_fire_at ASC, w.id ASC
		LIMIT $2
		FOR UPDATE OF w SKIP LOCKED
	`, now, limit)
	if err != nil {
		return nil, fmt.Errorf("claim due wakeups: %w", err)
	}
	defer rows.Close()
	return r.scanWorkerWakeupRows(rows)
}

func (r *WorkerRepo) scanWorkerWakeupRows(rows pgx.Rows) ([]workerports.WakeupRow, error) {
	var out []workerports.WakeupRow
	for rows.Next() {
		var (
			row                    workerports.WakeupRow
			keyID                  *string
			name, machine, agtType string
			targetSeats            []string
		)
		if err := rows.Scan(
			&row.ID, &row.ThreadID, &row.Number, &row.Body, &keyID, &row.FirstFireAt,
			&row.IntervalSeconds, &row.Days, &row.EndsAt, &row.NextFireAt,
			&row.FireCount, &row.SetByAgent, &row.SetBySession,
			&name, &machine, &agtType, &row.ThreadState, &row.ThreadScope,
			&row.ThreadOwnerID, &row.ThreadTeamID,
			&row.TargetCrewID, &targetSeats, &row.TargetLineageID,
		); err != nil {
			return nil, fmt.Errorf("scan wakeup row: %w", err)
		}
		var err error
		if row.Body, err = r.crypto.readContentText(domain.ThreadContentScope("wakeups", "body", row.ThreadID), keyID, row.Body); err != nil {
			return nil, fmt.Errorf("open wakeup %d body: %w", row.ID, err)
		}
		row.SetByHandle = domain.AgentHandle(name, machine, agtType)
		row.TargetSeats = seatKeysFromText(targetSeats)
		out = append(out, row)
	}
	return out, rows.Err()
}

func (r *WorkerRepo) ResolveWakeupRecipients(ctx context.Context, wakeup workerports.WakeupRow) (workerports.WakeupRecipients, error) {
	querier := QuerierFromContext(ctx, r.pool)
	var standingCrewID int64
	if err := querier.QueryRow(ctx, `
		SELECT crew_id FROM crew_threads
		WHERE thread_id = $1 AND plan_object = 'thread' AND left_plan_at IS NULL
	`, wakeup.ThreadID).Scan(&standingCrewID); err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return workerports.WakeupRecipients{}, fmt.Errorf("check standing crew of thread %d: %w", wakeup.ThreadID, err)
	}

	switch {
	case wakeup.TargetLineageID != nil:
		return resolveSelfWakeupRecipients(ctx, querier, wakeup.ThreadID, *wakeup.TargetLineageID)
	case len(wakeup.TargetSeats) > 0 && wakeup.TargetCrewID != nil:
		return resolveSeatWakeupRecipients(ctx, querier, wakeup.ThreadID, *wakeup.TargetCrewID, wakeup.TargetSeats, standingCrewID > 0)
	case standingCrewID > 0:
		return resolveStandingCrewWakeupRecipients(ctx, querier, wakeup.ThreadID, standingCrewID)
	default:
		return resolveThreadWakeupRecipients(ctx, querier, wakeup.ThreadID)
	}
}

func resolveSelfWakeupRecipients(ctx context.Context, querier Querier, threadID, lineageID int64) (workerports.WakeupRecipients, error) {
	targets, err := collectWakeupTargets(ctx, querier, `
		SELECT DISTINCT s.id, COALESCE(s.lineage_id, 0)
		FROM thread_participants tp
		JOIN agents a ON a.id = tp.agent_id
		JOIN sessions s ON s.agent_id = a.id
		WHERE tp.thread_id = $1
		  AND a.agent_type <> 'human'
		  AND s.lineage_id = $2
		  AND (tp.session_id IS NULL OR tp.session_id = s.id)
		  AND (s.ended_at IS NULL OR EXISTS (
		      SELECT 1 FROM handoffs h WHERE h.session_id = s.id AND `+handoffAwaitsSuccessorSQL("h")+`
		  ))
		ORDER BY s.id ASC
	`, threadID, lineageID)
	return workerports.WakeupRecipients{Targets: targets, Targeted: true}, err
}

func resolveSeatWakeupRecipients(ctx context.Context, querier Querier, threadID, crewID int64, seats []domain.SeatKey, standing bool) (workerports.WakeupRecipients, error) {
	seatNames := textKeys(seats)
	query := `
		SELECT DISTINCT h.seat_key, s.id, COALESCE(s.lineage_id, 0)
		FROM seat_holds h
		JOIN session_lineages l ON l.id = h.lineage_id
		JOIN sessions s ON s.id = l.current_session_id
		JOIN agents a ON a.id = s.agent_id
		JOIN thread_participants tp ON tp.thread_id = $1 AND tp.agent_id = a.id
		     AND (tp.session_id IS NULL OR tp.session_id = s.id)
		WHERE h.crew_id = $2
		  AND h.seat_key = ANY($3::text[])
		  AND h.ended_at IS NULL
		  AND a.agent_type <> 'human'
		  AND (s.ended_at IS NULL OR EXISTS (
		      SELECT 1 FROM handoffs hf WHERE hf.session_id = s.id AND ` + handoffAwaitsSuccessorSQL("hf") + `
		  ))
		ORDER BY s.id ASC, h.seat_key ASC
	`
	args := []any{threadID, crewID, seatNames}
	if standing {
		query = `
			SELECT DISTINCT ON (h.seat_key) h.seat_key, s.id, COALESCE(s.lineage_id, 0)
			FROM seat_holds h
			JOIN session_lineages l ON l.id = h.lineage_id
			JOIN sessions s ON s.id = l.current_session_id
			JOIN agents a ON a.id = s.agent_id
			JOIN thread_participants tp ON tp.thread_id = $1 AND tp.agent_id = a.id
			     AND (tp.session_id IS NULL OR tp.session_id = s.id)
			WHERE h.crew_id = $2
			  AND h.seat_key = ANY($3::text[])
			  AND h.ended_at IS NULL
			  AND a.agent_type <> 'human'
			  AND (s.ended_at IS NULL OR EXISTS (
			      SELECT 1 FROM handoffs hf WHERE hf.session_id = s.id AND ` + handoffAwaitsSuccessorSQL("hf") + `
			  ))
			ORDER BY h.seat_key,
			         (h.stops_since IS NOT NULL OR ` + sessionIsStoppingSQL("l", "$4") + `) ASC,
			         ` + sessionIsAwaySQL("l") + ` ASC,
			         (SELECT min(relay.started_at) FROM sessions relay WHERE relay.lineage_id = l.id) ASC,
			         h.started_at ASC,
			         h.id ASC
		`
		args = append(args, domain.ActionTypeSessionTerminate)
	}
	rows, err := querier.Query(ctx, query, args...)
	if err != nil {
		return workerports.WakeupRecipients{}, fmt.Errorf("resolve seat wakeup recipients: %w", err)
	}
	defer rows.Close()
	reachedSeats := make(map[domain.SeatKey]bool, len(seats))
	seenTargets := make(map[workerports.WakeupRecipientTarget]bool)
	var targets []workerports.WakeupRecipientTarget
	for rows.Next() {
		var seatKey string
		var target workerports.WakeupRecipientTarget
		if err := rows.Scan(&seatKey, &target.SessionID, &target.LineageID); err != nil {
			return workerports.WakeupRecipients{}, fmt.Errorf("scan seat wakeup recipient: %w", err)
		}
		reachedSeats[domain.SeatKey(seatKey)] = true
		if !seenTargets[target] {
			seenTargets[target] = true
			targets = append(targets, target)
		}
	}
	if err := rows.Err(); err != nil {
		return workerports.WakeupRecipients{}, err
	}
	var emptySeats []domain.SeatKey
	for _, seat := range seats {
		if !reachedSeats[seat] {
			emptySeats = append(emptySeats, seat)
		}
	}
	return workerports.WakeupRecipients{Targets: targets, EmptySeats: emptySeats, Targeted: true}, nil
}

func resolveStandingCrewWakeupRecipients(ctx context.Context, querier Querier, threadID, standingCrewID int64) (workerports.WakeupRecipients, error) {
	targets, err := collectWakeupTargets(ctx, querier, `
		SELECT id, lineage_id FROM (
			SELECT DISTINCT ON (h.seat_key) s.id, COALESCE(s.lineage_id, 0) AS lineage_id
			FROM seat_holds h
			JOIN session_lineages l ON l.id = h.lineage_id
			JOIN sessions s ON s.id = l.current_session_id
			JOIN agents a ON a.id = s.agent_id
			JOIN thread_participants tp ON tp.thread_id = $1 AND tp.agent_id = a.id
			     AND (tp.session_id IS NULL OR tp.session_id = s.id)
			WHERE h.crew_id = $2
			  AND h.seat_key IS NOT NULL
			  AND h.ended_at IS NULL
			  AND a.agent_type <> 'human'
			  AND (s.ended_at IS NULL OR EXISTS (
			      SELECT 1 FROM handoffs hf WHERE hf.session_id = s.id AND `+handoffAwaitsSuccessorSQL("hf")+`
			  ))
			ORDER BY h.seat_key,
			         (h.stops_since IS NOT NULL OR `+sessionIsStoppingSQL("l", "$3")+`) ASC,
			         `+sessionIsAwaySQL("l")+` ASC,
			         (SELECT min(relay.started_at) FROM sessions relay WHERE relay.lineage_id = l.id) ASC,
			         h.started_at ASC,
			         h.id ASC
		) seated
		UNION
		SELECT s.id, COALESCE(s.lineage_id, 0)
		FROM thread_participants tp
		JOIN agents a ON a.id = tp.agent_id
		JOIN sessions s ON s.agent_id = a.id
		WHERE tp.thread_id = $1
		  AND a.agent_type <> 'human'
		  AND (tp.session_id IS NULL OR tp.session_id = s.id)
		  AND (s.ended_at IS NULL OR EXISTS (
		      SELECT 1 FROM handoffs hf WHERE hf.session_id = s.id AND `+handoffAwaitsSuccessorSQL("hf")+`
		  ))
		  AND NOT EXISTS (
		      SELECT 1 FROM seat_holds h
		      WHERE h.lineage_id = s.lineage_id AND h.crew_id = $2 AND h.seat_key IS NOT NULL AND h.ended_at IS NULL
		  )
		ORDER BY id ASC
	`, threadID, standingCrewID, domain.ActionTypeSessionTerminate)
	return workerports.WakeupRecipients{Targets: targets, Targeted: true}, err
}

func resolveThreadWakeupRecipients(ctx context.Context, querier Querier, threadID int64) (workerports.WakeupRecipients, error) {
	targets, err := collectWakeupTargets(ctx, querier, `
		SELECT DISTINCT s.id, COALESCE(s.lineage_id, 0)
		FROM thread_participants tp
		JOIN agents a ON a.id = tp.agent_id
		JOIN sessions s ON s.agent_id = a.id
		WHERE tp.thread_id = $1
		  AND a.agent_type <> 'human'
		  AND (tp.session_id IS NULL OR tp.session_id = s.id)
		  AND (s.ended_at IS NULL OR EXISTS (
		      SELECT 1 FROM handoffs h WHERE h.session_id = s.id AND `+handoffAwaitsSuccessorSQL("h")+`
		  ))
		ORDER BY s.id ASC
	`, threadID)
	return workerports.WakeupRecipients{Targets: targets, Targeted: false}, err
}

func collectWakeupTargets(ctx context.Context, querier Querier, query string, args ...any) ([]workerports.WakeupRecipientTarget, error) {
	rows, err := querier.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("resolve wakeup recipients: %w", err)
	}
	defer rows.Close()
	var targets []workerports.WakeupRecipientTarget
	for rows.Next() {
		var t workerports.WakeupRecipientTarget
		if err := rows.Scan(&t.SessionID, &t.LineageID); err != nil {
			return nil, fmt.Errorf("scan wakeup recipient: %w", err)
		}
		targets = append(targets, t)
	}
	return targets, rows.Err()
}

func (r *WorkerRepo) MarkWakeupFired(
	ctx context.Context,
	id int64,
	msgID int64,
	listeningCount int,
	nextFireAt *time.Time,
	state, endReason string,
	now time.Time,
) error {
	querier := QuerierFromContext(ctx, r.pool)
	var (
		finishedAt *time.Time
		reasonPtr  *string
	)
	if state != string(domain.WakeupStateActive) {
		finishedAt = &now
		if endReason != "" {
			reasonPtr = &endReason
		}
	}
	if reasonPtr == nil {
		_, err := querier.Exec(ctx, `
			UPDATE wakeups
			SET fire_count = fire_count + 1,
			    last_fired_at = $1,
			    last_message_id = $2,
			    last_delivered_count = $3,
			    next_fire_at = $4,
			    state = $5,
			    end_reason = NULL,
			    finished_at = $6
			WHERE id = $7 AND state = 'active'
		`, now, msgID, listeningCount, nextFireAt, state, finishedAt, id)
		if err != nil {
			return fmt.Errorf("mark wakeup %d fired: %w", id, err)
		}
		return nil
	}
	locked, found, err := r.crypto.loadWakeupForUpdateByID(ctx, querier, id)
	if err != nil || !found {
		return err
	}
	sealed, err := r.crypto.sealWakeupFields(locked.threadID, locked.body, reasonPtr)
	if err != nil {
		return err
	}
	_, err = querier.Exec(ctx, `
		UPDATE wakeups
		SET fire_count = fire_count + 1,
		    last_fired_at = $1,
		    last_message_id = $2,
		    last_delivered_count = $3,
		    next_fire_at = $4,
		    state = $5,
		    body = $6,
		    end_reason = $7,
		    content_key_id = $8,
		    finished_at = $9
		WHERE id = $10 AND state = 'active'
	`, now, msgID, listeningCount, nextFireAt, state, sealed.body, sealed.endReason, sealed.keyID, finishedAt, id)
	if err != nil {
		return fmt.Errorf("mark wakeup %d fired: %w", id, err)
	}
	return nil
}

func (r *WorkerRepo) StopWakeup(ctx context.Context, id int64, state, endReason string, now time.Time) (bool, error) {
	querier := QuerierFromContext(ctx, r.pool)
	var reasonPtr *string
	if endReason != "" {
		reasonPtr = &endReason
	}
	locked, found, err := r.crypto.loadWakeupForUpdateByID(ctx, querier, id)
	if err != nil || !found {
		return false, err
	}
	sealed, err := r.crypto.sealWakeupFields(locked.threadID, locked.body, reasonPtr)
	if err != nil {
		return false, err
	}
	tag, err := querier.Exec(ctx, `
		UPDATE wakeups
		SET state = $1,
		    body = $2,
		    end_reason = $3,
		    content_key_id = $4,
		    next_fire_at = NULL,
		    finished_at = $5
		WHERE id = $6 AND state = 'active'
	`, state, sealed.body, sealed.endReason, sealed.keyID, now, id)
	if err != nil {
		return false, fmt.Errorf("stop wakeup %d: %w", id, err)
	}
	return tag.RowsAffected() > 0, nil
}
