package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
	uiports "odea/server/internal/ports/ui"
)

var _ uiports.UIActionsRepository = (*UIRepo)(nil)

// GetUIActionForClose loads the action type and current state for an action owned by ownerUserID.
func (r *UIRepo) GetUIActionForClose(ctx context.Context, actionID, ownerUserID int64) (uiports.UIActionCloseTarget, error) {
	var (
		actionType   string
		currentState string
	)
	err := r.q(ctx).QueryRow(ctx, `
		SELECT a.type, a.state
		FROM actions a
		JOIN sessions s ON s.id = a.target_session_id
		JOIN agents ag ON ag.id = s.agent_id
		JOIN machines m ON m.id = ag.machine_id
		WHERE a.id = $1 AND m.owner_user_id = $2
	`, actionID, ownerUserID).Scan(&actionType, &currentState)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return uiports.UIActionCloseTarget{}, domain.ErrNotFound
		}
		return uiports.UIActionCloseTarget{}, fmt.Errorf("load action %d: %w", actionID, err)
	}
	return uiports.UIActionCloseTarget{
		Type:  actionType,
		State: domain.ActionState(currentState),
	}, nil
}

// MarkPermissionWaitActionSeen records the operator acknowledgment metadata on an open permission_wait action.
func (r *UIRepo) MarkPermissionWaitActionSeen(ctx context.Context, actionID int64, closedBy string, seenAt time.Time) (bool, error) {
	var updated bool
	err := withinTxIfNeeded(ctx, r.pool, func(txCtx context.Context) error {
		q := r.q(txCtx)
		locked, found, err := r.crypto.lockActionForUpdate(txCtx, q, `a.id = $1 AND a.state = 'requested'`, actionID)
		if err != nil || !found {
			return err
		}
		if hasJSONObjectKey(locked.parameters, "vue") {
			return nil
		}
		nextParams, err := mergeJSONObjectKey(locked.parameters, "vue", map[string]string{
			"par": closedBy,
			"le":  seenAt.Format(time.RFC3339Nano),
		})
		if err != nil {
			return err
		}
		sealed, err := r.crypto.sealActionFields(locked.ownerUserID, locked.keyID, nextParams, locked.result)
		if err != nil {
			return err
		}
		if _, err := q.Exec(txCtx, `
			UPDATE actions
			SET parameters = $2, result = $3, content_key_id = $4
			WHERE id = $1
		`, actionID, nullableJSON(sealed.parameters), nullableJSON(sealed.result), sealed.keyID); err != nil {
			return err
		}
		updated = true
		return nil
	})
	if err != nil {
		return false, fmt.Errorf("mark permission wait %d seen: %w", actionID, err)
	}
	return updated, nil
}

// CloseUIAction transitions a requested or in-progress action to a terminal state.
func (r *UIRepo) CloseUIAction(ctx context.Context, actionID int64, state domain.ActionState, finishedAt time.Time, closedBy string) (bool, error) {
	var updated bool
	err := withinTxIfNeeded(ctx, r.pool, func(txCtx context.Context) error {
		q := r.q(txCtx)
		locked, found, err := r.crypto.lockActionForUpdate(txCtx, q,
			`a.id = $1 AND a.state IN ('requested', 'in_progress')`, actionID)
		if err != nil || !found {
			return err
		}
		nextResult, err := mergeJSONObjectKey(locked.result, "by", closedBy)
		if err != nil {
			return err
		}
		sealed, err := r.crypto.sealActionFields(locked.ownerUserID, locked.keyID, locked.parameters, nextResult)
		if err != nil {
			return err
		}
		if _, err := q.Exec(txCtx, `
			UPDATE actions
			SET state = $2, finished_at = $3, parameters = $4, result = $5, content_key_id = $6
			WHERE id = $1
		`, actionID, string(state), finishedAt, nullableJSON(sealed.parameters), nullableJSON(sealed.result), sealed.keyID); err != nil {
			return err
		}
		updated = true
		return nil
	})
	if err != nil {
		return false, fmt.Errorf("close action %d: %w", actionID, err)
	}
	return updated, nil
}

// ListOpenPermissionWaitCards returns the open permission wait cards (seen or not) of ownerUserID's live sessions.
func permissionWaitCardsSQL(typeParam, ownerParam string) string {
	return `
		SELECT x.id AS action_id, s.id AS session_id, COALESCE(x.parameters->>'since', '') AS since_key,
		       COALESCE(x.parameters->>'tool', '') AS tool, x.parameters, x.content_key_id,
		       ` + actionOwnerUserIDSQL("x") + ` AS action_owner_user_id, x.requested_at,
		       a.name || '@' || m.name AS handle, COALESCE(a.agent_type, '') AS agent_type,
		       COALESCE(a.repo, '') AS repo, m.name AS machine_name, s.code, COALESCE(s.role, '') AS role
		FROM actions x
		JOIN sessions s ON s.id = x.target_session_id
		JOIN agents a ON a.id = s.agent_id
		JOIN machines m ON m.id = a.machine_id
		WHERE x.type = ` + typeParam + ` AND x.state = 'requested' AND s.ended_at IS NULL
		  AND m.owner_user_id = ` + ownerParam
}

func (r *UIRepo) openPermissionWaitCard(card *uiports.PermissionWaitCard, actionOwnerID int64, keyID *string, rawPar []byte) error {
	rawPar, err := r.crypto.openActionJSON(actionOwnerID, "parameters", keyID, rawPar)
	if err != nil {
		return fmt.Errorf("open permission wait card %d: %w", card.ID, err)
	}
	if len(rawPar) == 0 {
		return nil
	}
	var rec struct {
		Description string          `json:"description"`
		Seen        json.RawMessage `json:"vue"`
	}
	if json.Unmarshal(rawPar, &rec) == nil {
		card.Description = rec.Description
		card.Seen = len(rec.Seen) > 0
	}
	return nil
}

func (r *UIRepo) ListOpenPermissionWaitCards(ctx context.Context, ownerUserID int64) ([]uiports.PermissionWaitCard, error) {
	rows, err := r.q(ctx).Query(ctx, permissionWaitCardsSQL("$1", "$2")+`
		ORDER BY COALESCE(x.parameters->>'since', ''), x.id
	`, domain.ActionTypePermissionWait, ownerUserID)
	if err != nil {
		return nil, fmt.Errorf("list open permission wait cards: %w", err)
	}
	defer rows.Close()
	var out []uiports.PermissionWaitCard
	for rows.Next() {
		var (
			c             uiports.PermissionWaitCard
			rawPar        []byte
			keyID         *string
			actionOwnerID int64
		)
		if err := rows.Scan(&c.ID, &c.SessionID, &c.Key, &c.Tool, &rawPar, &keyID, &actionOwnerID, &c.RequestedAt,
			&c.Handle, &c.AgentType, &c.Repo, &c.Machine, &c.SessionCode, &c.SessionRole); err != nil {
			return out, fmt.Errorf("scan permission wait card: %w", err)
		}
		if err := r.openPermissionWaitCard(&c, actionOwnerID, keyID, rawPar); err != nil {
			return out, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// ListOwnedThreadOpenSessionsForPermissionWaits lists open sessions owned by ownerUserID that participate in threadID.
func (r *UIRepo) ListOwnedThreadOpenSessionsForPermissionWaits(ctx context.Context, threadID, ownerUserID int64) ([]uiports.PermissionWaitCard, error) {
	rows, err := r.q(ctx).Query(ctx, `
		SELECT s.id, a.name || '@' || m.name, COALESCE(a.agent_type, ''), COALESCE(a.repo, ''), m.name,
		       s.code, COALESCE(s.role, '')
		FROM sessions s
		JOIN agents a ON a.id = s.agent_id
		JOIN machines m ON m.id = a.machine_id
		WHERE s.ended_at IS NULL AND m.owner_user_id = $2
		  AND EXISTS (
		      SELECT 1 FROM thread_participants tp
		      WHERE tp.thread_id = $1 AND tp.agent_id = s.agent_id
		        AND (tp.session_id IS NULL OR tp.session_id = s.id)
		  )
	`, threadID, ownerUserID)
	if err != nil {
		return nil, fmt.Errorf("list thread open sessions for permission waits: %w", err)
	}
	defer rows.Close()
	var out []uiports.PermissionWaitCard
	for rows.Next() {
		var c uiports.PermissionWaitCard
		if err := rows.Scan(&c.SessionID, &c.Handle, &c.AgentType, &c.Repo, &c.Machine, &c.SessionCode, &c.SessionRole); err == nil {
			out = append(out, c)
		}
	}
	return out, rows.Err()
}
