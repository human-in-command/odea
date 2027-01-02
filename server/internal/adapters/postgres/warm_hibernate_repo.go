package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
	handoffports "odea/server/internal/ports/handoff"
	launchports "odea/server/internal/ports/launch"
	workerports "odea/server/internal/ports/worker"
	"odea/shared/apiv3"
)

var (
	_ workerports.WarmHibernateRepository             = (*WorkerRepo)(nil)
	_ handoffports.WarmHibernateHandoffRepository     = (*OrchestrationRepo)(nil)
	_ launchports.WarmHibernateCancellationRepository = (*OrchestrationRepo)(nil)
)

const listWarmHibernateCandidatesSQL = `
		SELECT s.id,
		       u.id,
		       u.login,
		       ag.machine_id,
		       (s.ended_at IS NOT NULL) AS session_ended,
		       CASE
		           WHEN EXISTS (
		               SELECT 1
		               FROM actions la
		               WHERE la.type = $1
		                 AND la.state IN ('done', 'in_progress')
		                 AND s.spawn_action_id IS NOT NULL
		                 AND la.id = s.spawn_action_id
		           ) THEN TRUE
		           WHEN EXISTS (
		               SELECT 1
		               FROM actions la
		               WHERE la.type = $1
		                 AND la.state IN ('done', 'in_progress')
		                 AND (la.target_session_id = s.id OR la.result_session_id = s.id)
		           ) THEN TRUE
		           ELSE EXISTS (
		               SELECT 1
		               FROM actions la
		               LEFT JOIN installations li ON li.id = la.target_installation_id
		               WHERE la.type = $1
		                 AND la.state IN ('done', 'in_progress')
		                 AND s.session_key IS NOT NULL
		                 AND length(btrim(s.session_key)) > 0
		                 AND (
		                     la.result->>'session_key' = s.session_key
		                     OR la.result->>'session_id' = s.session_key
		                 )
		                 AND (
		                     li.machine_id = ag.machine_id
		                     OR (la.parameters ? '` + apiv3.ParamMachineID + `' AND (la.parameters->>'` + apiv3.ParamMachineID + `') ~ '^[0-9]+$' AND (la.parameters->>'` + apiv3.ParamMachineID + `')::bigint = ag.machine_id)
		                 )
		           )
		       END AS launched_by_agora,
		       EXISTS (
		           SELECT 1 FROM handoffs h
		           WHERE h.session_id = s.id AND h.state IN ('handoff_note', 'launch', 'hibernated')
		       ) AS has_active_handoff,
		       EXISTS (
		           SELECT 1 FROM handoffs hd
		           JOIN sessions succ ON succ.id = hd.successor_session_id
		           WHERE hd.session_id = s.id
		             AND hd.state = 'done'
		             AND succ.ended_at IS NULL
		       ) AS already_relayed,
		       EXISTS (
		           SELECT 1 FROM actions act
		           WHERE act.target_session_id = s.id
		             AND act.type = $2
		             AND act.state IN ('requested', 'in_progress')
		       ) AS has_pending_terminate,
		       EXISTS (
		           SELECT 1
		           FROM thread_participants tp
		           JOIN threads t ON t.id = tp.thread_id
		           WHERE tp.session_id = s.id
		             AND t.state = 'open'
		             AND t.archived_at IS NULL
		       ) AS has_open_thread,
		       (
		           SELECT COUNT(*)::int FROM handoffs ha
		           WHERE ha.session_id = s.id
		             AND ha.state = 'abandoned'
		             AND ha.trigger_kind = 'hibernate'
		       ) AS abandoned_hibernate_count,
		       (
		           SELECT MAX(ha.abandoned_at) FROM handoffs ha
		           WHERE ha.session_id = s.id
		             AND ha.state = 'abandoned'
		             AND ha.trigger_kind = 'hibernate'
		       ) AS last_abandoned_hibernate_at,
		       s.started_at,
		       (
		           SELECT MAX(m.created_at)
		           FROM messages m
		           WHERE m.author_session = s.id
		             AND m.deleted_at IS NULL
		       ) AS last_message_at,
		       (
		           SELECT MAX(am.minute)
		           FROM activity_minutes am
		           WHERE am.session_id = s.id
		             AND (
		                 am.working_seconds > 0
		                 OR am.requests > 0
		                 OR am.input_tokens > 0
		                 OR am.output_tokens > 0
		                 OR am.cache_write_tokens > 0
		             )
		       ) AS last_activity_minute,
		       COALESCE(sm.nature, '') AS metric_nature,
		       sm.context_used,
		       sm.tokens_request_count,
		       COALESCE((
		           SELECT SUM(am.input_tokens + am.output_tokens + COALESCE(am.cache_write_tokens, 0))
		           FROM activity_minutes am
		           WHERE am.session_id = s.id
		             AND am.minute >= date_trunc('minute', s.started_at)
		       ), 0)::bigint AS activity_cumulative_tokens,
		       u.warm_hibernate_enabled,
		       u.warm_hibernate_idle_minutes,
		       u.warm_hibernate_context_min,
		       u.warm_hibernate_fallback_requests,
		       u.warm_hibernate_fallback_tokens
		FROM sessions s
		JOIN agents ag ON ag.id = s.agent_id
		JOIN machines m ON m.id = ag.machine_id
		JOIN users u ON u.id = m.owner_user_id
		LEFT JOIN session_metrics sm ON sm.session_id = s.id
		WHERE s.ended_at IS NULL
		  AND ag.agent_type <> 'human'
		  AND u.warm_hibernate_enabled = TRUE
		ORDER BY s.id ASC
	`

// Returns facts only, for the pure domain evaluation: the rule decides, not the query.
func (r *WorkerRepo) ListWarmHibernateCandidates(ctx context.Context) ([]workerports.WarmHibernateCandidateRow, error) {
	q := QuerierFromContext(ctx, r.pool)
	rows, err := q.Query(ctx, listWarmHibernateCandidatesSQL,
		domain.ActionTypeSessionSpawn, domain.ActionTypeSessionTerminate)
	if err != nil {
		return nil, fmt.Errorf("list warm hibernate candidates: %w", err)
	}
	defer rows.Close()

	out := make([]workerports.WarmHibernateCandidateRow, 0)
	for rows.Next() {
		var row workerports.WarmHibernateCandidateRow
		if err := rows.Scan(
			&row.SessionID,
			&row.OwnerUserID,
			&row.OwnerLogin,
			&row.MachineID,
			&row.SessionEnded,
			&row.LaunchedByAgora,
			&row.HasActiveHandoff,
			&row.AlreadyRelayed,
			&row.HasPendingTerminate,
			&row.HasOpenThread,
			&row.AbandonedHibernateCount,
			&row.LastAbandonedHibernateAt,
			&row.StartedAt,
			&row.LastMessageAt,
			&row.LastActivityMinute,
			&row.MetricNature,
			&row.ContextUsed,
			&row.TokensRequestCount,
			&row.ActivityCumulativeToks,
			&row.Settings.Enabled,
			&row.Settings.IdleMinutes,
			&row.Settings.ContextMin,
			&row.Settings.FallbackRequests,
			&row.Settings.FallbackTokens,
		); err != nil {
			return nil, fmt.Errorf("scan warm hibernate candidate: %w", err)
		}
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	ids := make([]int64, 0, len(out))
	for _, row := range out {
		ids = append(ids, row.SessionID)
	}
	replaced, err := replacedSessions(ctx, q, r.crypto, ids)
	if err != nil {
		return nil, err
	}
	for i := range out {
		out[i].AlreadyRelayed = out[i].AlreadyRelayed || replaced[out[i].SessionID]
	}
	return out, nil
}

func (r *OrchestrationRepo) UpdateHandoffNoteAndHibernate(
	ctx context.Context,
	handoffID int64,
	noteText string,
	depositedAt time.Time,
) (domain.Handoff, error) {
	var out domain.Handoff
	err := withinTxIfNeeded(ctx, r.pool, func(txCtx context.Context) error {
		q := QuerierFromContext(txCtx, r.pool)
		locked, found, err := r.crypto.lockHandoffForUpdate(txCtx, q,
			`h.id = $1 AND h.state = 'handoff_note'`, handoffID)
		if err != nil {
			return err
		}
		if !found {
			return domain.ErrConflict
		}
		sealed, err := r.crypto.sealHandoffFields(locked.ownerUserID, locked.keyID, &noteText, locked.reason, locked.parameters)
		if err != nil {
			return err
		}
		out, err = r.crypto.scanHandoffRow(q.QueryRow(txCtx, `
			UPDATE handoffs
			SET state = 'hibernated',
			    handoff_note = $2,
			    reason = $3,
			    parameters = $4,
			    content_key_id = $5,
			    deposited_at = $6,
			    due_at = NULL
			WHERE id = $1
			RETURNING `+handoffSelectColumns("")+`
		`, handoffID, sealed.handoffNote, sealed.reason, nullableJSON(sealed.parameters), sealed.keyID, depositedAt))
		return err
	})
	if err != nil {
		if errors.Is(err, domain.ErrConflict) {
			return domain.Handoff{}, domain.ErrConflict
		}
		return domain.Handoff{}, fmt.Errorf("update handoff %d note and hibernate: %w", handoffID, err)
	}
	return out, nil
}

// excludeSessionID skips that session's handoffs, so a shutting-down session cannot wake itself.
func (r *OrchestrationRepo) ListHibernatedHandoffIDsForThread(ctx context.Context, threadID int64, excludeSessionID *int64) ([]int64, error) {
	q := QuerierFromContext(ctx, r.pool)
	var excludeArg *int64
	if excludeSessionID != nil && *excludeSessionID > 0 {
		excludeArg = excludeSessionID
	}
	rows, err := q.Query(ctx, `
		SELECT DISTINCT h.id
		FROM handoffs h
		JOIN thread_participants tp ON tp.session_id = h.session_id
		JOIN threads t ON t.id = tp.thread_id
		WHERE tp.thread_id = $1
		  AND t.state = 'open'
		  AND t.archived_at IS NULL
		  AND h.state = 'hibernated'
		  AND ($2::bigint IS NULL OR h.session_id <> $2)
		ORDER BY h.id ASC
	`, threadID, excludeArg)
	if err != nil {
		return nil, fmt.Errorf("list hibernated handoffs for thread %d: %w", threadID, err)
	}
	defer rows.Close()

	ids := make([]int64, 0)
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("scan hibernated handoff id: %w", err)
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func (r *OrchestrationRepo) ListHibernatedHandoffIDsForSessionLine(ctx context.Context, threadID, sessionID int64) ([]int64, error) {
	q := QuerierFromContext(ctx, r.pool)
	rows, err := q.Query(ctx, sessionLineSQL+`
		SELECT DISTINCT h.id
		FROM handoffs h
		JOIN thread_participants tp ON tp.session_id = h.session_id
		JOIN threads t ON t.id = tp.thread_id
		WHERE tp.thread_id = $2
		  AND t.state = 'open'
		  AND t.archived_at IS NULL
		  AND h.state = 'hibernated'
		  AND h.session_id IN (SELECT id FROM line)
		ORDER BY h.id ASC
	`, sessionID, threadID)
	if err != nil {
		return nil, fmt.Errorf("list hibernated handoffs of the line of session %d in thread %d: %w", sessionID, threadID, err)
	}
	defer rows.Close()

	ids := make([]int64, 0)
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("scan hibernated handoff id of the line: %w", err)
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// Atomic: prevents double spawns on concurrent message bursts.
func (r *OrchestrationRepo) ClaimHibernatedHandoffForLaunch(
	ctx context.Context,
	handoffID int64,
	dueAt time.Time,
) (domain.Handoff, error) {
	q := QuerierFromContext(ctx, r.pool)
	out, err := r.crypto.scanHandoffRow(q.QueryRow(ctx, `
		UPDATE handoffs
		SET state = 'launch',
		    due_at = $2,
		    wake_wait_cause = NULL,
		    wake_waiting_since = NULL,
		    wake_thread_id = NULL
		WHERE id = $1 AND state = 'hibernated'
		RETURNING `+handoffSelectColumns("")+`
	`, handoffID, dueAt))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.Handoff{}, domain.ErrConflict
		}
		return domain.Handoff{}, fmt.Errorf("claim hibernated handoff %d for launch: %w", handoffID, err)
	}
	return out, nil
}

func (r *OrchestrationRepo) SetHandoffLaunchAction(ctx context.Context, handoffID, actionID int64) (domain.Handoff, error) {
	q := QuerierFromContext(ctx, r.pool)
	out, err := r.crypto.scanHandoffRow(q.QueryRow(ctx, `
		UPDATE handoffs
		SET action_id = $2
		WHERE id = $1 AND state = 'launch'
		RETURNING `+handoffSelectColumns("")+`
	`, handoffID, actionID))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.Handoff{}, domain.ErrConflict
		}
		return domain.Handoff{}, fmt.Errorf("set launch action %d on handoff %d: %w", actionID, handoffID, err)
	}
	return out, nil
}

// Once per handoff and thread: an existing line is updated, never duplicated.
func (r *OrchestrationRepo) PostHandoffStageLines(
	ctx context.Context,
	predecessorSessionID int64,
	content string,
	eventData []byte,
	now time.Time,
) ([]domain.HandoffTransferredThread, error) {
	if predecessorSessionID <= 0 || strings.TrimSpace(content) == "" {
		return nil, nil
	}
	q := QuerierFromContext(ctx, r.pool)
	var line struct {
		Handoff struct {
			HandoffID int64  `json:"handoff_id"`
			Stage     string `json:"stage"`
		} `json:"handoff"`
	}
	if err := json.Unmarshal(eventData, &line); err != nil {
		return nil, fmt.Errorf("post handoff stage lines for session %d: decode event data: %w", predecessorSessionID, err)
	}
	handoffID := line.Handoff.HandoffID
	if handoffID <= 0 {
		return nil, fmt.Errorf("post handoff stage lines for session %d: no handoff id in event data", predecessorSessionID)
	}
	targets, err := handoffStageTargetThreads(ctx, q, predecessorSessionID)
	if err != nil {
		return nil, err
	}
	out := make([]domain.HandoffTransferredThread, 0)
	for _, tgt := range targets {
		existingID, err := handoffStageLineID(ctx, q, tgt.threadID, handoffID, line.Handoff.Stage)
		if err != nil {
			return nil, err
		}
		msgID := existingID
		if msgID > 0 {
			if err := updateHandoffStageLine(ctx, q, msgID, tgt.threadID, content, eventData, r.crypto); err != nil {
				return nil, err
			}
		} else {
			msgID, err = insertHandoffStageLine(ctx, q, tgt, content, eventData, now, r.crypto)
			if err != nil {
				return nil, err
			}
		}
		out = append(out, domain.HandoffTransferredThread{ThreadID: tgt.threadID, MessageID: msgID})
	}
	return out, nil
}

type handoffStageTargetThread struct {
	threadID    int64
	ownerUserID *int64
	teamID      *int64
}

func handoffStageTargetThreads(ctx context.Context, q Querier, predecessorSessionID int64) ([]handoffStageTargetThread, error) {
	rows, err := q.Query(ctx, `
		SELECT DISTINCT ON (tp.thread_id)
		       tp.thread_id, t.owner_user_id, t.team_id
		FROM thread_participants tp
		JOIN threads t ON t.id = tp.thread_id
		WHERE tp.session_id = $1
		  AND t.state = 'open'
		  AND t.archived_at IS NULL
		  AND EXISTS (
			      SELECT 1 FROM thread_participants other
			      WHERE other.thread_id = tp.thread_id
			        AND other.session_id IS DISTINCT FROM $1
			  )
		ORDER BY tp.thread_id ASC
	`, predecessorSessionID)
	if err != nil {
		return nil, fmt.Errorf("post handoff stage lines for session %d: %w", predecessorSessionID, err)
	}
	defer rows.Close()
	var targets []handoffStageTargetThread
	for rows.Next() {
		var tgt handoffStageTargetThread
		if err := rows.Scan(&tgt.threadID, &tgt.ownerUserID, &tgt.teamID); err != nil {
			return nil, fmt.Errorf("scan handoff stage line target: %w", err)
		}
		targets = append(targets, tgt)
	}
	return targets, rows.Err()
}

// Returns 0 when the thread has no such line.
func handoffStageLineID(ctx context.Context, q Querier, threadID, handoffID int64, stage string) (int64, error) {
	var found int64
	err := eachRow(ctx, q, func(rows pgx.Rows) error {
		var id int64
		var eventData []byte
		if err := rows.Scan(&id, &eventData); err != nil {
			return err
		}
		if found == 0 && domain.IsSameHandoffLine(stage, domain.HandoffLineStage(eventData)) {
			found = id
		}
		return nil
	}, `
		SELECT m.id, m.event_data
		FROM messages m
		WHERE m.thread_id = $1
		  AND m.event = 'invited'
		  AND (m.event_data->'handoff'->>'handoff_id')::bigint = $2
		ORDER BY m.id ASC
	`, threadID, handoffID)
	if err != nil {
		return 0, fmt.Errorf("find handoff stage line of thread %d: %w", threadID, err)
	}
	return found, nil
}

func updateHandoffStageLine(ctx context.Context, q Querier, messageID, threadID int64, content string, eventData []byte, enc contentCrypto) error {
	var existingKeyID *string
	if err := q.QueryRow(ctx, `SELECT content_key_id FROM messages WHERE id = $1 AND thread_id = $2`, messageID, threadID).Scan(&existingKeyID); err != nil {
		return fmt.Errorf("load handoff stage line %d of thread %d: %w", messageID, threadID, err)
	}
	silent := domain.IsSilentSystemMessage(domain.MessageKindSystem, string(domain.MessageEventInvited), eventData)
	sealedContent, sealedEventData, newKeyID, err := enc.sealSystemMessage(threadID, content, eventData, existingKeyID != nil)
	if err != nil {
		return err
	}
	if _, err := q.Exec(ctx, `
		UPDATE messages
		SET content = $1, event_data = $2, silent = $5, content_key_id = $6
		WHERE id = $3 AND thread_id = $4
	`, sealedContent, nullableJSON(sealedEventData), messageID, threadID, silent, newKeyID); err != nil {
		return fmt.Errorf("update handoff stage line %d of thread %d: %w", messageID, threadID, err)
	}
	return nil
}

func insertHandoffStageLine(ctx context.Context, q Querier, tgt handoffStageTargetThread, content string, eventData []byte, now time.Time, enc contentCrypto) (int64, error) {
	silent := domain.IsSilentSystemMessage(domain.MessageKindSystem, string(domain.MessageEventInvited), eventData)
	sealedContent, sealedEventData, contentKeyID, err := enc.sealSystemMessage(tgt.threadID, content, eventData, false)
	if err != nil {
		return 0, err
	}
	var id int64
	err = q.QueryRow(ctx, `
		INSERT INTO messages (
			thread_id, owner_user_id, team_id, kind,
			content, event, event_data, created_at, silent, content_key_id
		)
		VALUES ($1, $2, $3, 'system', $4, 'invited', $5, $6, $7, $8)
		RETURNING id
	`, tgt.threadID, tgt.ownerUserID, tgt.teamID, sealedContent, nullableJSON(sealedEventData), now, silent, contentKeyID).Scan(&id)
	if err != nil {
		return 0, fmt.Errorf("insert handoff stage line of thread %d: %w", tgt.threadID, err)
	}
	if err := advanceThreadLastMessage(ctx, q, tgt.threadID, id); err != nil {
		return 0, err
	}
	return id, nil
}

func (r *OrchestrationRepo) HibernatedHandoffExists(ctx context.Context, sessionID int64) (bool, error) {
	q := QuerierFromContext(ctx, r.pool)
	var exists bool
	if err := q.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM handoffs WHERE session_id = $1 AND state = 'hibernated')
	`, sessionID).Scan(&exists); err != nil {
		return false, fmt.Errorf("check hibernated handoff for session %d: %w", sessionID, err)
	}
	return exists, nil
}

func (r *OrchestrationRepo) DepositedHandoffExists(ctx context.Context, sessionID int64) (bool, error) {
	return hasSurvivingDepositedHandoff(ctx, QuerierFromContext(ctx, r.pool), sessionID)
}

func (r *OrchestrationRepo) AbandonDepositedHandoff(ctx context.Context, sessionID int64, cause domain.HandoffAbandonCause, reason string, now time.Time) (bool, error) {
	affected, err := abandonDepositedHandoffNotesTx(ctx, r.pool, r.crypto, sessionID, cause, reason, now)
	return affected > 0, err
}

// Only a row still hibernated moves: a wake-up that claimed it first is never undone.
// A false result means the caller must refuse the gesture.
func (r *OrchestrationRepo) AbandonHibernatedHandoff(ctx context.Context, sessionID int64, cause domain.HandoffAbandonCause, reason string, now time.Time) (bool, error) {
	trimmed := domain.TruncateRunes(strings.TrimSpace(reason), 500)
	var abandoned bool
	err := withinTxIfNeeded(ctx, r.pool, func(txCtx context.Context) error {
		q := QuerierFromContext(txCtx, r.pool)
		locked, err := r.crypto.lockHandoffsForUpdate(txCtx, q, `h.session_id = $1 AND h.state = 'hibernated'`, sessionID)
		if err != nil {
			return err
		}
		for _, row := range locked {
			nextReason := nullableText(trimmed)
			if nextReason == nil {
				nextReason = row.reason
			}
			if nextReason == nil {
				def := "sleep ended"
				nextReason = &def
			}
			sealed, err := r.crypto.sealHandoffFields(row.ownerUserID, row.keyID, row.handoffNote, nextReason, row.parameters)
			if err != nil {
				return err
			}
			if _, err := q.Exec(txCtx, `
				UPDATE handoffs
				SET state = 'abandoned',
				    due_at = NULL,
				    abandoned_at = COALESCE(abandoned_at, $2),
				    seen_at = COALESCE(seen_at, $2),
				    handoff_note = $3,
				    reason = $4,
				    parameters = $5,
				    content_key_id = $6,
				    abandon_cause = $7,
				    wake_wait_cause = NULL,
				    wake_waiting_since = NULL,
				    wake_thread_id = NULL
				WHERE id = $1
			`, row.id, now, sealed.handoffNote, sealed.reason, nullableJSON(sealed.parameters), sealed.keyID, string(cause)); err != nil {
				return err
			}
			abandoned = true
		}
		return freeEndedSeats(txCtx, &CrewRepo{pool: r.pool, crypto: r.crypto}, now, sessionID)
	})
	if err != nil {
		return false, fmt.Errorf("abandon hibernated handoff of session %d: %w", sessionID, err)
	}
	return abandoned, nil
}
