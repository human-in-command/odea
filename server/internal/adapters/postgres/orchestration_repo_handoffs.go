package postgres

import (
	"context"
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
	"time"
)

func (r *OrchestrationRepo) GetBlockingHandoffStateBySession(ctx context.Context, sessionID int64) (domain.HandoffState, error) {
	q := QuerierFromContext(ctx, r.pool)
	var state string
	err := q.QueryRow(ctx, `
		SELECT state
		FROM handoffs
		WHERE session_id = $1
		  AND state IN ('handoff_note', 'launch', 'hibernated', 'done')
		ORDER BY CASE state
			WHEN 'done' THEN 0
			WHEN 'launch' THEN 1
			WHEN 'handoff_note' THEN 2
			WHEN 'hibernated' THEN 3
		END, id DESC
		LIMIT 1
	`, sessionID).Scan(&state)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", nil
		}
		return "", fmt.Errorf("get blocking handoff state for session %d: %w", sessionID, err)
	}
	return domain.HandoffState(state), nil
}

func (r *OrchestrationRepo) CreateHandoff(ctx context.Context, h domain.Handoff) (domain.Handoff, error) {
	state := h.State
	if state == "" {
		state = domain.HandoffStateNote
	}
	triggerKind := h.TriggerKind
	if triggerKind == "" {
		triggerKind = "manual"
	}
	creditSwitch := handoffCreditSwitchValue(h.CreditSwitch, h.Parameters)
	var out domain.Handoff
	err := withinTxIfNeeded(ctx, r.pool, func(txCtx context.Context) error {
		q := QuerierFromContext(txCtx, r.pool)
		var lockedID int64
		if err := q.QueryRow(txCtx, `SELECT id FROM sessions WHERE id = $1 FOR UPDATE`, h.SessionID).Scan(&lockedID); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return domain.NotFound(apiv3.CodeUnknownSession, fmt.Sprintf("Session %d was not found.", h.SessionID), "Verify the session identifier.")
			}
			return fmt.Errorf("lock session %d for handoff creation: %w", h.SessionID, err)
		}
		existingState, err := r.GetBlockingHandoffStateBySession(txCtx, h.SessionID)
		if err != nil {
			return err
		}
		if ref := domain.CheckSessionHandoffCreation(h.SessionID, existingState); ref != nil {
			return ref
		}
		sealed, err := r.crypto.sealHandoffInsert(txCtx, q, h.OwnerUserID, h.AgentID, nullableText(h.HandoffNote), nullableText(h.Reason), h.Parameters)
		if err != nil {
			return fmt.Errorf("create handoff for session %d: %w", h.SessionID, err)
		}
		rowOut, err := r.crypto.scanHandoffRow(q.QueryRow(txCtx, `
			INSERT INTO handoffs (
				session_id, agent_id, state, requester_kind, requester_agent_id,
				requester_session_id, requester_handle, requester_name, owner_user_id,
				parameters, credit_switch, handoff_note, action_id, reason, requested_at, due_at,
				deposited_at, trigger_kind, trigger_context, trigger_threshold, content_key_id,
				wait_cause, waiting_since
			)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $20, $11, $12, $13, $14, $15, $16, $17, $18, $19, $21, $22, $23)
			RETURNING `+handoffSelectColumns("")+`
		`, h.SessionID, h.AgentID, state, h.RequesterKind, h.RequesterAgentID,
			h.RequesterSessionID, h.RequesterHandle, nullableText(h.RequesterName), h.OwnerUserID,
			nullableJSON(sealed.parameters), sealed.handoffNote, h.ActionID, sealed.reason,
			h.RequestedAt, h.DueAt, h.DepositedAt, triggerKind, h.TriggerContext, h.TriggerThreshold, creditSwitch, sealed.keyID,
			nonEmptyStringPtr(string(h.WaitCause)), h.WaitingSince))
		if err != nil {
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == "23505" {
				return domain.ErrConflict
			}
			return fmt.Errorf("create handoff for session %d: %w", h.SessionID, err)
		}
		out = rowOut
		return nil
	})
	if err != nil {
		return domain.Handoff{}, err
	}
	return out, nil
}

func (r *OrchestrationRepo) GetHandoffByID(ctx context.Context, id int64) (domain.Handoff, error) {
	q := QuerierFromContext(ctx, r.pool)
	out, err := r.crypto.scanHandoffRow(q.QueryRow(ctx, `
		SELECT `+handoffSelectColumns("")+`
		FROM handoffs
		WHERE id = $1
	`, id))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.Handoff{}, domain.ErrNotFound
		}
		return domain.Handoff{}, fmt.Errorf("get handoff %d: %w", id, err)
	}
	return out, nil
}

func (r *OrchestrationRepo) GetActiveHandoffBySession(ctx context.Context, sessionID int64) (domain.Handoff, error) {
	q := QuerierFromContext(ctx, r.pool)
	out, err := r.crypto.scanHandoffRow(q.QueryRow(ctx, `
		SELECT `+handoffSelectColumns("")+`
		FROM handoffs
		WHERE session_id = $1 AND state IN ('handoff_note', 'launch')
		LIMIT 1
	`, sessionID))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.Handoff{}, domain.ErrNotFound
		}
		return domain.Handoff{}, fmt.Errorf("get active handoff for session %d: %w", sessionID, err)
	}
	return out, nil
}

func (r *OrchestrationRepo) GetActiveHandoffsBySessions(ctx context.Context, sessionIDs []int64) (map[int64]domain.Handoff, error) {
	out := make(map[int64]domain.Handoff, len(sessionIDs))
	if len(sessionIDs) == 0 {
		return out, nil
	}
	querier := QuerierFromContext(ctx, r.pool)
	rows, err := querier.Query(ctx, `
		SELECT DISTINCT ON (session_id) `+handoffSelectColumns("")+`
		FROM handoffs
		WHERE session_id = ANY($1::bigint[]) AND state IN ('handoff_note', 'launch')
		ORDER BY session_id ASC, id DESC
	`, sessionIDs)
	if err != nil {
		return nil, fmt.Errorf("get active handoffs (%d sessions): %w", len(sessionIDs), err)
	}
	defer rows.Close()
	for rows.Next() {
		handoffRow, err := r.crypto.scanHandoffRow(rows)
		if err != nil {
			return nil, fmt.Errorf("scan active handoff: %w", err)
		}
		out[handoffRow.SessionID] = handoffRow
	}
	return out, rows.Err()
}

func (r *OrchestrationRepo) ListHandoffsByOwner(ctx context.Context, ownerUserID int64, includeSeen bool, limit int) ([]domain.Handoff, error) {
	if limit <= 0 {
		limit = 50
	}
	q := QuerierFromContext(ctx, r.pool)
	rows, err := q.Query(ctx, `
		SELECT `+handoffSelectColumns("h")+`
		FROM handoffs h
		JOIN agents a ON a.id = h.agent_id
		JOIN machines m ON m.id = a.machine_id
		WHERE (h.owner_user_id = $1 OR m.owner_user_id = $1)
		  AND ($2::boolean OR h.seen_at IS NULL)
		ORDER BY h.requested_at DESC, h.id DESC
		LIMIT $3
	`, ownerUserID, includeSeen, limit)
	if err != nil {
		return nil, fmt.Errorf("list handoffs for owner %d: %w", ownerUserID, err)
	}
	defer rows.Close()

	out := make([]domain.Handoff, 0)
	for rows.Next() {
		h, err := r.crypto.scanHandoffRow(rows)
		if err != nil {
			return nil, fmt.Errorf("scan handoff: %w", err)
		}
		out = append(out, h)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate handoffs: %w", err)
	}
	return out, nil
}

func (r *OrchestrationRepo) MarkHandoffSeen(ctx context.Context, handoffID int64, ownerUserID int64, seenAt time.Time) (domain.Handoff, error) {
	q := QuerierFromContext(ctx, r.pool)
	out, err := r.crypto.scanHandoffRow(q.QueryRow(ctx, `
		UPDATE handoffs h
		SET seen_at = COALESCE(h.seen_at, $3)
		FROM agents a
		JOIN machines m ON m.id = a.machine_id
		WHERE h.id = $1
		  AND a.id = h.agent_id
		  AND (h.owner_user_id = $2 OR m.owner_user_id = $2)
		RETURNING `+handoffSelectColumns("h")+`
	`, handoffID, ownerUserID, seenAt))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.Handoff{}, domain.ErrNotFound
		}
		return domain.Handoff{}, fmt.Errorf("mark handoff %d seen: %w", handoffID, err)
	}
	return out, nil
}

func (r *OrchestrationRepo) UpdateHandoffNoteAndLaunch(ctx context.Context, handoffID int64, noteText string, actionID int64, depositedAt time.Time) (domain.Handoff, error) {
	newDueAt := depositedAt.Add(15 * time.Minute)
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
			SET state = 'launch',
			    handoff_note = $2,
			    reason = $3,
			    parameters = $4,
			    content_key_id = $5,
			    action_id = $6,
			    requested_at = CASE WHEN trigger_kind = 'auto' AND deposited_at IS NOT NULL THEN $7 ELSE requested_at END,
			    deposited_at = COALESCE(deposited_at, $7),
			    due_at = $8,
			    wait_cause = NULL,
			    waiting_since = NULL
			WHERE id = $1
			RETURNING `+handoffSelectColumns("")+`
		`, handoffID, sealed.handoffNote, sealed.reason, nullableJSON(sealed.parameters), sealed.keyID, actionID, depositedAt, newDueAt))
		return err
	})
	if err != nil {
		if errors.Is(err, domain.ErrConflict) {
			return domain.Handoff{}, domain.ErrConflict
		}
		return domain.Handoff{}, fmt.Errorf("update handoff %d note and launch: %w", handoffID, err)
	}
	return out, nil
}

func (r *OrchestrationRepo) GetHandoffByActionID(ctx context.Context, actionID int64) (domain.Handoff, error) {
	q := QuerierFromContext(ctx, r.pool)
	out, err := r.crypto.scanHandoffRow(q.QueryRow(ctx, `
		SELECT `+handoffSelectColumns("")+`
		FROM handoffs
		WHERE action_id = $1
		ORDER BY id DESC
		LIMIT 1
	`, actionID))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.Handoff{}, domain.ErrNotFound
		}
		return domain.Handoff{}, fmt.Errorf("get handoff by action %d: %w", actionID, err)
	}
	return out, nil
}

func (r *OrchestrationRepo) GetSessionAutoHandoffGuard(ctx context.Context, sessionID int64) (domain.AutoHandoffGuard, error) {
	q := QuerierFromContext(ctx, r.pool)
	var out domain.AutoHandoffGuard
	err := q.QueryRow(ctx, `
		SELECT (s.ended_at IS NOT NULL) AS session_ended,
		       EXISTS (
		           SELECT 1
		           FROM actions la
		           LEFT JOIN installations li ON li.id = la.target_installation_id
		           WHERE la.type = $2
		             AND (la.result_session_id IS NULL OR la.result_session_id = s.id)
		             AND (
		                 la.result_session_id = s.id
		                 OR (
		                     length(btrim(COALESCE(s.session_key, ''))) > 0
		                     AND (
		                         btrim(COALESCE(la.result->>'session_key', '')) = btrim(s.session_key)
		                         OR btrim(COALESCE(la.parameters->>'`+apiv3.ParamSessionKey+`', '')) = btrim(s.session_key)
		                     )
		                     AND (
		                         li.machine_id = ag.machine_id
		                         OR (la.parameters ? '`+apiv3.ParamMachineID+`' AND (la.parameters->>'`+apiv3.ParamMachineID+`') ~ '^[0-9]+$' AND (la.parameters->>'`+apiv3.ParamMachineID+`')::bigint = ag.machine_id)
		                     )
		                 )
		                 OR (
		                     la.target_session_id = s.id
		                     AND la.result_session_id IS NULL
		                 )
		             )
		       ) AS launched_by_agora,
		       EXISTS (
		           SELECT 1 FROM handoffs h
		           WHERE h.session_id = s.id AND h.state IN ('handoff_note', 'launch')
		       ) AS has_active,
		       EXISTS (
		           SELECT 1 FROM handoffs hd
		           JOIN sessions succ ON succ.id = hd.successor_session_id
		           WHERE hd.session_id = s.id
		             AND hd.state = 'done'
		             AND succ.ended_at IS NULL
		       ) AS already_relayed,
		       EXISTS (
		           SELECT 1 FROM actions a
		           WHERE a.target_session_id = s.id
		             AND a.type = $3
		             AND a.state IN ('requested', 'in_progress')
		       ) AS has_pending_terminate,
		       (
		           SELECT COUNT(*)::int
		           FROM handoffs h
		           WHERE h.session_id = s.id AND h.state = 'abandoned' AND h.trigger_kind = 'auto'
		       ) AS abandoned_count,
		       (
		           SELECT MAX(h.abandoned_at)
		           FROM handoffs h
		           WHERE h.session_id = s.id AND h.state = 'abandoned' AND h.trigger_kind = 'auto'
		       ) AS last_abandoned_at,
		       (
		           SELECT MAX(h.requested_at)
		           FROM handoffs h
		           WHERE h.trigger_kind = 'auto'
		             AND h.owner_user_id = m.owner_user_id
		             AND NOT (h.state = 'handoff_note' AND h.deposited_at IS NOT NULL)
		       ) AS last_owner_auto_at,
		       m.owner_user_id
		FROM sessions s
		JOIN agents ag ON ag.id = s.agent_id
		JOIN machines m ON m.id = ag.machine_id
		WHERE s.id = $1
	`, sessionID, domain.ActionTypeSessionSpawn, domain.ActionTypeSessionTerminate).Scan(
		&out.SessionEnded,
		&out.LaunchedByAgora,
		&out.HasActiveHandoff,
		&out.AlreadyRelayed,
		&out.HasPendingTerminate,
		&out.AbandonedCount,
		&out.LastAbandonedAt,
		&out.LastOwnerAutoAt,
		&out.OwnerUserID,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.AutoHandoffGuard{}, domain.ErrNotFound
		}
		return domain.AutoHandoffGuard{}, fmt.Errorf("get auto handoff guard for session %d: %w", sessionID, err)
	}
	replaced, err := replacedSessions(ctx, q, r.crypto, []int64{sessionID})
	if err != nil {
		return domain.AutoHandoffGuard{}, err
	}
	out.Replaced = replaced[sessionID]
	out.AlreadyRelayed = out.AlreadyRelayed || out.Replaced
	return out, nil
}

func (r *OrchestrationRepo) InsertSessionBreadcrumb(ctx context.Context, toAgent int64, toSession *int64, kind, line string, now time.Time) (int64, error) {
	querier := QuerierFromContext(ctx, r.pool)
	line = domain.TruncateBreadcrumbLine(line)
	storedLine, keyID, err := r.crypto.sealBreadcrumbLine(ctx, querier, toAgent, nil, line)
	if err != nil {
		return 0, err
	}
	var id int64
	err = querier.QueryRow(ctx, `
		INSERT INTO breadcrumbs (to_agent, to_session, kind, line, created_at, content_key_id)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id
	`, toAgent, toSession, kind, storedLine, now, keyID).Scan(&id)
	if err != nil {
		return 0, fmt.Errorf("insert session breadcrumb: %w", err)
	}
	return id, nil
}

func fillHandoffNullables(h *domain.Handoff, reqName, note, endMode, reason *string) {
	if reqName != nil {
		h.RequesterName = *reqName
	}
	if note != nil {
		h.HandoffNote = *note
	}
	if endMode != nil {
		h.EndMode = *endMode
	}
	if reason != nil {
		h.Reason = *reason
	}
}
