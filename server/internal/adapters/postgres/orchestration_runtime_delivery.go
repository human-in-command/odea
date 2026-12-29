package postgres

// Orchestration runtime delivery: claim and release, credit-paused handling,
// session delivery states, heartbeats and compactions.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5"
	"odea/server/internal/domain"
	"time"
)

func (r *OrchestrationRepo) ClaimSessionDelivery(ctx context.Context, sessionID, machineID int64, deliverer string, now time.Time) (domain.SessionDeliverer, error) {
	q := QuerierFromContext(ctx, r.pool)
	var out domain.SessionDeliverer
	err := q.QueryRow(ctx, `
		INSERT INTO session_deliverers (session_id, machine_id, deliverer, claimed_at, heartbeat_at, renewed_at)
		VALUES ($1, $2, $3, $4, $4, $4)
		ON CONFLICT (session_id) DO UPDATE
		SET machine_id = EXCLUDED.machine_id,
		    deliverer = EXCLUDED.deliverer,
		    heartbeat_at = EXCLUDED.heartbeat_at,
		    renewed_at = EXCLUDED.renewed_at
		RETURNING session_id, machine_id, deliverer, claimed_at, heartbeat_at
	`, sessionID, machineID, deliverer, now).Scan(
		&out.SessionID, &out.MachineID, &out.Deliverer, &out.ClaimedAt, &out.HeartbeatAt,
	)
	if err != nil {
		return domain.SessionDeliverer{}, fmt.Errorf("claim delivery for session %d: %w", sessionID, err)
	}
	_, err = q.Exec(ctx, `
		UPDATE sessions
		SET last_seen_at = $2
		WHERE id = $1
	`, sessionID, now)
	if err != nil {
		return domain.SessionDeliverer{}, fmt.Errorf("mark session %d seen on claim: %w", sessionID, err)
	}
	return out, nil
}

func (r *OrchestrationRepo) ReleaseSessionDelivery(ctx context.Context, sessionID, machineID int64) error {
	q := QuerierFromContext(ctx, r.pool)
	_, err := q.Exec(ctx, `
		DELETE FROM session_deliverers
		WHERE session_id = $1 AND machine_id = $2
	`, sessionID, machineID)
	if err != nil {
		return fmt.Errorf("release delivery for session %d: %w", sessionID, err)
	}
	return nil
}

// deliveryHeldSQL is when the delivery to session s stopped because it is being
// switched to another subscription. Waking it then would put two sessions at
// work in the same files; what it does not get goes to its successor, or to it
// again if the switch is abandoned.
const deliveryHeldSQL = `(
		           SELECT hs.requested_at FROM handoffs hs
		           WHERE hs.session_id = s.id
		             AND hs.state = 'launch'
		             AND hs.credit_switch
		       )`

func (r *OrchestrationRepo) GetDeliverySessionState(ctx context.Context, sessionID int64) (domain.DeliverySessionState, error) {
	q := QuerierFromContext(ctx, r.pool)
	var (
		st             domain.DeliverySessionState
		deliverer      *string
		blocked        *string
		adapter        string
		agentType      string
		model          string
		toolAccountID  *int64
		installationID *int64
	)
	err := q.QueryRow(ctx, `
		SELECT s.id, s.agent_id, a.machine_id, m.owner_user_id, s.code, s.wake_mode,
		       sd.deliverer,
		       `+deliveryHeldSQL+`, s.ended_at, s.inbox_msg_cursor, s.inbox_bc_cursor,
		       s.delivery_blocked, COALESCE(s.delivery_blocked_author, ''), COALESCE(s.turn_failure_kind, ''),
		       s.adapter, a.agent_type,
		       COALESCE(s.model, ''), s.tool_account_id, s.installation_id
		FROM sessions s
		JOIN agents a ON a.id = s.agent_id
		JOIN machines m ON m.id = a.machine_id
		LEFT JOIN session_deliverers sd ON sd.session_id = s.id
		WHERE s.id = $1
	`, sessionID).Scan(
		&st.SessionID, &st.AgentID, &st.MachineID, &st.OwnerUserID, &st.Code, &st.WakeMode,
		&deliverer, &st.HeldAt, &st.EndedAt, &st.InboxMsgCursor, &st.InboxBCCursor,
		&blocked, &st.DeliveryBlockedAuthor, &st.TurnFailureKind,
		&adapter, &agentType, &model, &toolAccountID, &installationID,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.DeliverySessionState{}, domain.ErrNotFound
		}
		return domain.DeliverySessionState{}, fmt.Errorf("get delivery state for session %d: %w", sessionID, err)
	}
	if deliverer != nil {
		st.Deliverer = *deliverer
	}
	if blocked != nil {
		st.DeliveryBlocked = *blocked
	}
	if err := r.applyDeliveryCredit(ctx, []deliverySessionMeta{{
		state:          &st,
		adapter:        adapter,
		agentType:      agentType,
		model:          model,
		toolAccountID:  toolAccountID,
		installationID: installationID,
	}}); err != nil {
		return domain.DeliverySessionState{}, err
	}
	return st, nil
}

func (r *OrchestrationRepo) GetDeliverySessionStates(ctx context.Context, sessionIDs []int64) (map[int64]domain.DeliverySessionState, error) {
	out := make(map[int64]domain.DeliverySessionState, len(sessionIDs))
	if len(sessionIDs) == 0 {
		return out, nil
	}
	q := QuerierFromContext(ctx, r.pool)
	rows, err := q.Query(ctx, `
		SELECT s.id, s.agent_id, a.machine_id, m.owner_user_id, s.code, s.wake_mode,
		       sd.deliverer,
		       `+deliveryHeldSQL+`, s.ended_at, s.inbox_msg_cursor, s.inbox_bc_cursor,
		       s.delivery_blocked, COALESCE(s.delivery_blocked_author, ''), COALESCE(s.turn_failure_kind, ''),
		       s.adapter, a.agent_type,
		       COALESCE(s.model, ''), s.tool_account_id, s.installation_id
		FROM sessions s
		JOIN agents a ON a.id = s.agent_id
		JOIN machines m ON m.id = a.machine_id
		LEFT JOIN session_deliverers sd ON sd.session_id = s.id
		WHERE s.id = ANY($1::bigint[])
	`, sessionIDs)
	if err != nil {
		return nil, fmt.Errorf("get delivery states for %d sessions: %w", len(sessionIDs), err)
	}
	defer rows.Close()

	states := make([]domain.DeliverySessionState, 0, len(sessionIDs))
	metas := make([]deliverySessionMeta, 0, len(sessionIDs))
	for rows.Next() {
		var (
			st             domain.DeliverySessionState
			deliverer      *string
			blocked        *string
			adapter        string
			agentType      string
			model          string
			toolAccountID  *int64
			installationID *int64
		)
		if err := rows.Scan(
			&st.SessionID, &st.AgentID, &st.MachineID, &st.OwnerUserID, &st.Code, &st.WakeMode,
			&deliverer, &st.HeldAt, &st.EndedAt, &st.InboxMsgCursor, &st.InboxBCCursor,
			&blocked, &st.DeliveryBlockedAuthor, &st.TurnFailureKind,
			&adapter, &agentType, &model, &toolAccountID, &installationID,
		); err != nil {
			return nil, fmt.Errorf("scan delivery session state: %w", err)
		}
		if deliverer != nil {
			st.Deliverer = *deliverer
		}
		if blocked != nil {
			st.DeliveryBlocked = *blocked
		}
		states = append(states, st)
		metas = append(metas, deliverySessionMeta{
			adapter:        adapter,
			agentType:      agentType,
			model:          model,
			toolAccountID:  toolAccountID,
			installationID: installationID,
		})
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate delivery session states: %w", err)
	}
	for i := range states {
		metas[i].state = &states[i]
	}
	if err := r.applyDeliveryCredit(ctx, metas); err != nil {
		return nil, err
	}
	for _, st := range states {
		out[st.SessionID] = st
	}
	return out, nil
}

// UpdateDeliveryHeartbeat: the heartbeat writes delivery_blocked only with
// author 'delivery', and clears only its own state — an empty blocked never
// erases a 'turn' failure, a non-empty one never overwrites it.
// last_seen_at is always refreshed; only the three blocked columns depend on
// the author (that part is UpdateDeliveryBlockageOnly's, already written).
func (r *OrchestrationRepo) UpdateDeliveryHeartbeat(ctx context.Context, sessionID int64, blocked *string, now time.Time) error {
	q := QuerierFromContext(ctx, r.pool)
	if _, err := q.Exec(ctx, `UPDATE sessions SET last_seen_at = $2 WHERE id = $1`, sessionID, now); err != nil {
		return fmt.Errorf("update delivery heartbeat for session %d: %w", sessionID, err)
	}
	if blocked != nil {
		if err := r.UpdateDeliveryBlockageOnly(ctx, sessionID, *blocked, now); err != nil {
			return err
		}
	}
	if _, err := q.Exec(ctx, `UPDATE session_deliverers SET heartbeat_at = $2 WHERE session_id = $1`, sessionID, now); err != nil {
		return fmt.Errorf("update deliverer heartbeat for session %d: %w", sessionID, err)
	}
	return nil
}

// HasOtherDeliveryClaimSince implements ports.ConnectorDeliveryParityRepository.
// renewed_at moves at every claim, including one that renews an older claim.
func (r *OrchestrationRepo) HasOtherDeliveryClaimSince(ctx context.Context, machineID int64, since time.Time, known []int64) (bool, error) {
	q := QuerierFromContext(ctx, r.pool)
	var found bool
	err := q.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1
			FROM session_deliverers sd
			JOIN sessions s ON s.id = sd.session_id
			WHERE sd.machine_id = $1 AND sd.deliverer = 'connector'
			  AND s.ended_at IS NULL AND sd.renewed_at > $2
			  AND NOT (s.id = ANY($3::bigint[]))
		)
	`, machineID, since, known).Scan(&found)
	if err != nil {
		return false, fmt.Errorf("check delivery claims of machine %d: %w", machineID, err)
	}
	return found, nil
}

// GetMaxDeliveryIDs returns the current highest message ID and breadcrumb ID.
func (r *OrchestrationRepo) GetMaxDeliveryIDs(ctx context.Context) (int64, int64, error) {
	q := QuerierFromContext(ctx, r.pool)
	var maxMsg, maxBC int64
	if err := q.QueryRow(ctx, `
		SELECT COALESCE((SELECT MAX(id) FROM messages), 0),
		       COALESCE((SELECT MAX(id) FROM breadcrumbs), 0)
	`).Scan(&maxMsg, &maxBC); err != nil {
		return 0, 0, fmt.Errorf("query max delivery ids: %w", err)
	}
	return maxMsg, maxBC, nil
}

// GetSessionSuccessorID returns the most recent successor session ID for an ended session, if any.
func (r *OrchestrationRepo) GetSessionSuccessorID(ctx context.Context, sessionID int64) (*int64, error) {
	q := QuerierFromContext(ctx, r.pool)
	var succID int64
	err := q.QueryRow(ctx, `
		SELECT id
		FROM sessions
		WHERE relaunch_of = $1
		ORDER BY id DESC
		LIMIT 1
	`, sessionID).Scan(&succID)
	if err == nil {
		return &succID, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return nil, fmt.Errorf("query session successor by relaunch_of for %d: %w", sessionID, err)
	}
	err = q.QueryRow(ctx, `
		SELECT successor_session_id
		FROM handoffs
		WHERE source_session_id = $1
		  AND successor_session_id IS NOT NULL
		ORDER BY id DESC
		LIMIT 1
	`, sessionID).Scan(&succID)
	if err == nil {
		return &succID, nil
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return nil, fmt.Errorf("query session successor by handoff for %d: %w", sessionID, err)
}

// GetSessionContextUsed returns the previously recorded context_used for a session, if any.
func (r *OrchestrationRepo) GetSessionContextUsed(ctx context.Context, sessionID int64) (*int, error) {
	q := QuerierFromContext(ctx, r.pool)
	var ctxUsed *int
	err := q.QueryRow(ctx, `
		SELECT context_used
		FROM session_metrics
		WHERE session_id = $1
	`, sessionID).Scan(&ctxUsed)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("query session context_used for %d: %w", sessionID, err)
	}
	return ctxUsed, nil
}

// CompleteOpenCompactionsForSession closes all open manual compaction actions
// for a session as 'done' when a metrics update observes context dropping by >50%.
func (r *OrchestrationRepo) CompleteOpenCompactionsForSession(
	ctx context.Context,
	sessionID int64,
	contextBefore, contextAfter int,
	now time.Time,
) ([]int64, error) {
	resJSON, _ := json.Marshal(compactionResult{ContextAfter: contextAfter, ContextBefore: contextBefore, Observed: "metrics"})
	var ids []int64
	err := withinTxIfNeeded(ctx, r.pool, func(txCtx context.Context) error {
		q := QuerierFromContext(txCtx, r.pool)
		rows, err := q.Query(txCtx, `
			SELECT a.id, a.parameters, a.content_key_id, `+actionOwnerUserIDSQL("a")+`
			FROM actions a
			WHERE a.target_session_id = $1
			  AND a.type = $2
			  AND a.state IN ('requested', 'in_progress')
			ORDER BY a.id ASC
			FOR UPDATE OF a
		`, sessionID, domain.ActionTypeSessionCompact)
		if err != nil {
			return err
		}
		type lockedCompaction struct {
			id          int64
			params      []byte
			keyID       *string
			ownerUserID int64
		}
		var list []lockedCompaction
		for rows.Next() {
			var item lockedCompaction
			if err := rows.Scan(&item.id, &item.params, &item.keyID, &item.ownerUserID); err != nil {
				rows.Close()
				return fmt.Errorf("scan completed compaction id: %w", err)
			}
			list = append(list, item)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return err
		}
		rows.Close()
		for _, item := range list {
			plainParams, err := r.crypto.openActionJSON(item.ownerUserID, "parameters", item.keyID, item.params)
			if err != nil {
				return err
			}
			sealed, err := r.crypto.sealActionFields(item.ownerUserID, item.keyID, plainParams, resJSON)
			if err != nil {
				return err
			}
			if _, err := q.Exec(txCtx, `
				UPDATE actions
				SET state = 'done',
				    finished_at = $2,
				    parameters = $3,
				    result = $4,
				    content_key_id = $5
				WHERE id = $1
			`, item.id, now, nullableJSON(sealed.parameters), nullableJSON(sealed.result), sealed.keyID); err != nil {
				return err
			}
			ids = append(ids, item.id)
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("complete open compactions for session %d: %w", sessionID, err)
	}
	return ids, nil
}
