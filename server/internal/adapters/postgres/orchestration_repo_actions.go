package postgres

import (
	"context"
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
	"strings"
	"time"
)

func (r *OrchestrationRepo) CreateAction(ctx context.Context, a domain.Action) (domain.Action, error) {
	if err := domain.CheckGenericActionType(a.Type); err != nil {
		return domain.Action{}, err
	}
	q := QuerierFromContext(ctx, r.pool)
	depth := a.Depth
	if depth < 1 {
		depth = 1
	}
	state := a.State
	if state == "" {
		state = domain.ActionStateRequested
	}
	resultSessionID := resolveActionResultSessionID(a.ResultSessionID, a.Result)
	sealed, err := r.crypto.sealActionInsert(ctx, q, a.TargetInstallationID, a.TargetSessionID, a.TargetToolAccountID, a.Parameters, a.Result)
	if err != nil {
		return domain.Action{}, fmt.Errorf("create action %q: %w", a.Type, err)
	}
	var agreedWith *int64
	if a.Type == domain.ActionTypeSessionSpawn {
		agreedWith = a.ParentActionID
	}
	out, err := r.crypto.scanActionRow(q.QueryRow(ctx, `
		INSERT INTO actions (
			type, target_session_id, target_installation_id, target_tool_account_id,
			requester_kind, requester_agent_id, requester_session_id, requester_handle,
			origin_thread_id, parent_action_id, depth, state, parameters, result,
			result_session_id, requested_at, finished_at, content_key_id, replaces_session_id, agreement_id
		)
		VALUES (
			$1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14,
			(SELECT s.id FROM sessions s WHERE s.id = $17::bigint), $15, $16, $18, $19,
			COALESCE($20::bigint, (SELECT parent.agreement_id FROM actions parent WHERE parent.id = $21::bigint))
		)
		RETURNING `+actionSelectColumns("")+`
	`, a.Type, a.TargetSessionID, a.TargetInstallationID, a.TargetToolAccountID,
		a.RequesterKind, a.RequesterAgentID, a.RequesterSessionID, a.RequesterHandle,
		a.OriginThreadID, a.ParentActionID, depth, state, nullableJSON(sealed.parameters), nullableJSON(sealed.result),
		a.RequestedAt, a.FinishedAt, resultSessionID, sealed.keyID, a.ReplacesSessionID, a.AgreementID, agreedWith))
	if err != nil {
		return domain.Action{}, fmt.Errorf("create action %q: %w", a.Type, err)
	}
	return out, nil
}

func (r *OrchestrationRepo) GetActionByID(ctx context.Context, id int64) (domain.Action, error) {
	q := QuerierFromContext(ctx, r.pool)
	out, err := r.crypto.scanActionRow(q.QueryRow(ctx, `
		SELECT `+actionSelectColumns("")+`
		FROM actions
		WHERE id = $1
	`, id))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.Action{}, domain.ErrNotFound
		}
		return domain.Action{}, fmt.Errorf("get action %d: %w", id, err)
	}
	if err := r.attachActionStructureOrigins(ctx, &out); err != nil {
		return domain.Action{}, err
	}
	return out, nil
}

func (r *OrchestrationRepo) GetActionOwnership(ctx context.Context, actionID int64) (int64, int64, error) {
	q := QuerierFromContext(ctx, r.pool)
	var machineID, ownerUserID int64
	err := q.QueryRow(ctx, `
		SELECT COALESCE(mi.id, ms.id, mp.id, 0),
		       COALESCE(mi.owner_user_id, ms.owner_user_id, mp.owner_user_id, ta.owner_user_id, 0)
		FROM actions a
		LEFT JOIN installations i ON i.id = a.target_installation_id
		LEFT JOIN machines mi ON mi.id = i.machine_id
		LEFT JOIN sessions s ON s.id = a.target_session_id
		LEFT JOIN agents ag ON ag.id = s.agent_id
		LEFT JOIN machines ms ON ms.id = ag.machine_id
		LEFT JOIN machines mp ON (a.parameters ? '`+apiv3.ParamMachineID+`' AND mp.id = (a.parameters->>'`+apiv3.ParamMachineID+`')::bigint)
		LEFT JOIN tool_accounts ta ON ta.id = a.target_tool_account_id
		WHERE a.id = $1
	`, actionID).Scan(&machineID, &ownerUserID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return 0, 0, domain.ErrNotFound
		}
		return 0, 0, fmt.Errorf("get action %d ownership: %w", actionID, err)
	}
	return machineID, ownerUserID, nil
}

func (r *OrchestrationRepo) ClaimPendingActionsForMachine(ctx context.Context, machineID int64, limit int) ([]domain.Action, error) {
	if limit <= 0 {
		limit = 20
	}
	q := QuerierFromContext(ctx, r.pool)
	rows, err := q.Query(ctx, `
		WITH candidate AS (
			SELECT a.id
			FROM actions a
			LEFT JOIN installations i ON i.id = a.target_installation_id
			LEFT JOIN sessions s ON s.id = a.target_session_id
			LEFT JOIN agents ag ON ag.id = s.agent_id
			WHERE a.state = 'requested'
			  -- Only claim connector-executable action types; human-lane actions
			  -- such as permission_wait and odea/session.compact must never be
			  -- claimed by a machine connector poll.
			  AND a.type = ANY($3::text[])
			  AND (a.type <> $4 OR i.tool_update_capable)
			  AND (
			      i.machine_id = $1
			      OR ag.machine_id = $1
			      OR (a.parameters ? '`+apiv3.ParamMachineID+`' AND (a.parameters->>'`+apiv3.ParamMachineID+`')::bigint = $1)
			  )
			ORDER BY a.requested_at ASC, a.id ASC
			LIMIT $2
			FOR UPDATE OF a SKIP LOCKED
		)
		UPDATE actions a
		SET state = 'in_progress'
		FROM candidate c
		WHERE a.id = c.id
		RETURNING `+actionSelectColumns("a")+`
	`, machineID, limit, domain.ConnectorActionTypes(), domain.ActionTypeHostToolUpdate)
	if err != nil {
		return nil, fmt.Errorf("claim pending actions for machine %d: %w", machineID, err)
	}
	defer rows.Close()

	out := make([]domain.Action, 0)
	for rows.Next() {
		a, err := r.crypto.scanActionRow(rows)
		if err != nil {
			return nil, fmt.Errorf("scan claimed action: %w", err)
		}
		out = append(out, a)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate claimed actions: %w", err)
	}
	ptrs := make([]*domain.Action, len(out))
	for index := range out {
		ptrs[index] = &out[index]
	}
	if err := r.attachActionStructureOrigins(ctx, ptrs...); err != nil {
		return nil, err
	}
	return out, nil
}

func (r *OrchestrationRepo) CompleteAction(ctx context.Context, actionID int64, state string, result []byte, finishedAt time.Time) (domain.Action, error) {
	resultSessionID, hasSessionIDKey := parseActionResultSessionID(result)
	var out domain.Action
	err := withinTxIfNeeded(ctx, r.pool, func(txCtx context.Context) error {
		q := QuerierFromContext(txCtx, r.pool)
		locked, found, err := r.crypto.lockActionForUpdate(txCtx, q, `a.id = $1 AND a.state IN ('requested', 'in_progress')`, actionID)
		if err != nil {
			return err
		}
		if !found {
			return domain.ErrConflict
		}
		nextResult := result
		if locked.resultSessionID != nil && !hasSessionIDKey {
			nextResult, err = mergeJSONObjectKey(result, "session_id", *locked.resultSessionID)
			if err != nil {
				return err
			}
		}
		sealed, err := r.crypto.sealActionFields(locked.ownerUserID, locked.keyID, locked.parameters, nextResult)
		if err != nil {
			return err
		}
		out, err = r.crypto.scanActionRow(q.QueryRow(txCtx, `
			UPDATE actions
			SET state = $2,
			    parameters = $3,
			    result = $4,
			    content_key_id = $5,
			    result_session_id = COALESCE(
			        (SELECT s.id FROM sessions s WHERE s.id = $7::bigint),
			        actions.result_session_id
			    ),
			    finished_at = $6
			WHERE id = $1
			RETURNING `+actionSelectColumns("")+`
		`, actionID, state, nullableJSON(sealed.parameters), nullableJSON(sealed.result), sealed.keyID, finishedAt, resultSessionID))
		if err != nil {
			return err
		}
		return r.attachActionStructureOrigins(txCtx, &out)
	})
	if err != nil {
		if errors.Is(err, domain.ErrConflict) {
			return domain.Action{}, domain.ErrConflict
		}
		return domain.Action{}, fmt.Errorf("complete action %d: %w", actionID, err)
	}
	return out, nil
}

func (r *OrchestrationRepo) FindUnattachedSpawnActionBySessionKey(ctx context.Context, machineID int64, sessionKey string) (domain.Action, error) {
	q := QuerierFromContext(ctx, r.pool)
	out, err := r.crypto.scanActionRow(q.QueryRow(ctx, `
		SELECT `+actionSelectColumns("a")+`
		FROM actions a
		LEFT JOIN installations i ON i.id = a.target_installation_id
		WHERE a.type = $3
		  AND a.state IN ('in_progress', 'done')
		  AND a.target_session_id IS NULL
		  AND a.result_session_id IS NULL
		  AND a.result->>'session_key' = $2
		  AND (
		      i.machine_id = $1
		      OR (a.parameters ? '`+apiv3.ParamMachineID+`' AND (a.parameters->>'`+apiv3.ParamMachineID+`')::bigint = $1)
		  )
		ORDER BY a.id DESC
		LIMIT 1
	`, machineID, sessionKey, domain.ActionTypeSessionSpawn))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.Action{}, domain.ErrNotFound
		}
		return domain.Action{}, fmt.Errorf("find unattached spawn action for key %q on machine %d: %w", sessionKey, machineID, err)
	}
	if err := r.attachActionStructureOrigins(ctx, &out); err != nil {
		return domain.Action{}, err
	}
	return out, nil
}

func (r *OrchestrationRepo) FindSpawnActionForSession(ctx context.Context, sessionID, machineID int64, sessionKey string) (domain.Action, error) {
	q := QuerierFromContext(ctx, r.pool)
	out, err := r.crypto.scanActionRow(q.QueryRow(ctx, `
		SELECT `+actionSelectColumns("a")+`
		FROM actions a
		LEFT JOIN installations i ON i.id = a.target_installation_id
		WHERE a.type = $4
		  AND (a.result_session_id IS NULL OR a.result_session_id = $1::bigint)
		  AND (
		      a.result_session_id = $1::bigint
		      OR (
		          length(btrim($3::text)) > 0
		          AND (
		              btrim(COALESCE(a.result->>'session_key', '')) = btrim($3::text)
		              OR btrim(COALESCE(a.parameters->>'`+apiv3.ParamSessionKey+`', '')) = btrim($3::text)
		          )
		          AND (
		              i.machine_id = $2::bigint
		              OR (a.parameters ? '`+apiv3.ParamMachineID+`' AND (a.parameters->>'`+apiv3.ParamMachineID+`') ~ '^[0-9]+$' AND (a.parameters->>'`+apiv3.ParamMachineID+`')::bigint = $2::bigint)
		          )
		      )
		      OR (
		          a.target_session_id = $1::bigint
		          AND a.result_session_id IS NULL
		      )
		  )
		ORDER BY CASE
		    WHEN a.result_session_id = $1::bigint THEN 0
		    WHEN length(btrim($3::text)) > 0 AND (
		        btrim(COALESCE(a.result->>'session_key', '')) = btrim($3::text)
		        OR btrim(COALESCE(a.parameters->>'`+apiv3.ParamSessionKey+`', '')) = btrim($3::text)
		    ) THEN 1
		    ELSE 2
		END, a.id DESC
		LIMIT 1
	`, sessionID, machineID, strings.TrimSpace(sessionKey), domain.ActionTypeSessionSpawn))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.Action{}, domain.ErrNotFound
		}
		return domain.Action{}, fmt.Errorf("find spawn action for session %d: %w", sessionID, err)
	}
	if err := r.attachActionStructureOrigins(ctx, &out); err != nil {
		return domain.Action{}, err
	}
	return out, nil
}

// The alive rule is the domain's ChainAlive (#1007 C); firstTurnOverSQL is shared with ListOpenCreditSessions.
func (r *OrchestrationRepo) FindAliveChainLaunch(ctx context.Context, requesterKind domain.RequesterKind, requesterAgentID, requesterSessionID *int64, threadID int64, role string, now time.Time) (domain.Action, bool, error) {
	q := QuerierFromContext(ctx, r.pool)
	cutoff := now.Add(-domain.ChainAliveMaxAge).UTC()
	out, err := r.crypto.scanActionRow(q.QueryRow(ctx, `
		SELECT `+actionSelectColumns("a")+`
		FROM actions a
		WHERE a.type = $7
		  AND a.parameters->>'`+apiv3.ParamChoice+`' = 'odea'
		  AND a.requester_kind = $1
		  AND COALESCE(a.requester_agent_id, 0) = COALESCE($2, 0)
		  AND COALESCE(a.requester_session_id, 0) = COALESCE($3, 0)
		  AND a.parameters ? '`+apiv3.ParamThreadID+`'
		  AND (a.parameters->>'`+apiv3.ParamThreadID+`') ~ '^[0-9]+$'
		  AND (a.parameters->>'`+apiv3.ParamThreadID+`')::bigint = $4
		  AND COALESCE(a.parameters->>'`+apiv3.ParamRole+`', '') = $5
		  AND (
		      (a.state IN ('requested', 'in_progress') AND a.requested_at > $6)
		      OR (
		          a.state = 'done'
		          AND a.result_session_id IS NOT NULL
		          AND EXISTS (
		              SELECT 1 FROM sessions s
		              WHERE s.id = a.result_session_id
		                AND s.ended_at IS NULL
		                AND NOT `+
		firstTurnOverSQL+
		`
		                AND s.started_at > $6
		          )
		      )
		  )
		ORDER BY a.id DESC
		LIMIT 1
	`, requesterKind, requesterAgentID, requesterSessionID, threadID, role, cutoff, domain.ActionTypeSessionSpawn))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.Action{}, false, nil
		}
		return domain.Action{}, false, fmt.Errorf("find alive chain launch: %w", err)
	}
	return out, true, nil
}
