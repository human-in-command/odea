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
	tag, err := r.q(ctx).Exec(ctx, `
		UPDATE actions
		SET parameters = COALESCE(parameters, '{}'::jsonb)
		    || jsonb_build_object('vue', jsonb_build_object('par', $2::text, 'le', $3::text))
		WHERE id = $1 AND state = 'requested' AND NOT (COALESCE(parameters, '{}'::jsonb) ? 'vue')
	`, actionID, closedBy, seenAt.Format(time.RFC3339Nano))
	if err != nil {
		return false, fmt.Errorf("mark permission wait %d seen: %w", actionID, err)
	}
	return tag.RowsAffected() > 0, nil
}

// CloseUIAction transitions a requested or in-progress action to a terminal state.
func (r *UIRepo) CloseUIAction(ctx context.Context, actionID int64, state domain.ActionState, finishedAt time.Time, closedBy string) (bool, error) {
	tag, err := r.q(ctx).Exec(ctx, `
		UPDATE actions
		SET state = $1,
		    finished_at = $2,
		    result = COALESCE(result, '{}'::jsonb) || jsonb_build_object('by', $4::text)
		WHERE id = $3 AND state IN ('requested', 'in_progress')
	`, string(state), finishedAt, actionID, closedBy)
	if err != nil {
		return false, fmt.Errorf("close action %d: %w", actionID, err)
	}
	return tag.RowsAffected() > 0, nil
}

// ListOpenPermissionWaitCards returns the open permission wait cards (seen or not) of ownerUserID's live sessions.
func (r *UIRepo) ListOpenPermissionWaitCards(ctx context.Context, ownerUserID int64) ([]uiports.PermissionWaitCard, error) {
	rows, err := r.q(ctx).Query(ctx, `
		SELECT x.id, s.id, COALESCE(x.parameters->>'depuis', ''),
		       COALESCE(x.parameters->>'tool', ''), x.parameters, x.requested_at,
		       a.name || '@' || m.name, COALESCE(a.agent_type, ''), COALESCE(a.repo, ''), m.name,
		       s.code, COALESCE(s.role, '')
		FROM actions x
		JOIN sessions s ON s.id = x.target_session_id
		JOIN agents a ON a.id = s.agent_id
		JOIN machines m ON m.id = a.machine_id
		WHERE x.type = $1 AND x.state = 'requested' AND s.ended_at IS NULL
		  AND m.owner_user_id = $2
		ORDER BY COALESCE(x.parameters->>'depuis', ''), x.id
	`, domain.ActionTypePermissionWait, ownerUserID)
	if err != nil {
		return nil, fmt.Errorf("list open permission wait cards: %w", err)
	}
	defer rows.Close()
	var out []uiports.PermissionWaitCard
	for rows.Next() {
		var (
			c      uiports.PermissionWaitCard
			rawPar []byte
		)
		if err := rows.Scan(&c.ID, &c.SessionID, &c.Key, &c.Tool, &rawPar, &c.RequestedAt,
			&c.Handle, &c.AgentType, &c.Repo, &c.Machine, &c.SessionCode, &c.SessionRole); err != nil {
			return out, fmt.Errorf("scan permission wait card: %w", err)
		}
		if len(rawPar) > 0 {
			var rec struct {
				Description string          `json:"description"`
				Seen        json.RawMessage `json:"vue"`
			}
			if json.Unmarshal(rawPar, &rec) == nil {
				c.Description = rec.Description
				c.Seen = len(rec.Seen) > 0
			}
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
