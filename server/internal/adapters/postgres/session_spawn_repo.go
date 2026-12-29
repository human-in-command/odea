package postgres

import (
	"context"
	"fmt"
)

// AttachSessionToSpawnAction links a freshly started session to the spawn
// action that created it and records the canonical spawn_action_id (and
// target tool_account_id) on the session row. Read paths join through
// sessions.spawn_action_id instead of scanning actions.result JSONB.
func (r *OrchestrationRepo) AttachSessionToSpawnAction(ctx context.Context, actionID, sessionID int64) (bool, error) {
	var attached bool
	err := withinTxIfNeeded(ctx, r.pool, func(txCtx context.Context) error {
		q := QuerierFromContext(txCtx, r.pool)
		locked, found, err := r.crypto.lockActionForUpdate(txCtx, q,
			`a.id = $1 AND a.target_session_id IS NULL AND a.result_session_id IS NULL`, actionID)
		if err != nil || !found {
			return err
		}
		nextResult, err := mergeJSONObjectKey(locked.result, "session_id", sessionID)
		if err != nil {
			return err
		}
		nextOwnerID := locked.ownerUserID
		if locked.targetInstallationID == nil {
			nextOwnerID, err = resolveActionOwnerUserID(txCtx, q, locked.targetInstallationID, &sessionID, locked.targetToolAccountID)
			if err != nil {
				return err
			}
		}
		sealed, err := r.crypto.sealActionFields(nextOwnerID, locked.keyID, locked.parameters, nextResult)
		if err != nil {
			return err
		}
		if _, err := q.Exec(txCtx, `
			UPDATE actions
			SET target_session_id = $2,
			    result_session_id = $2,
			    parameters = $3,
			    result = $4,
			    content_key_id = $5
			WHERE id = $1
		`, actionID, sessionID, nullableJSON(sealed.parameters), nullableJSON(sealed.result), sealed.keyID); err != nil {
			return fmt.Errorf("attach session %d to spawn action %d: %w", sessionID, actionID, err)
		}
		if _, err := q.Exec(txCtx, `
			UPDATE sessions
			SET spawn_action_id = $2,
			    tool_account_id = COALESCE($3, tool_account_id),
			    installation_id = COALESCE($4, installation_id)
			WHERE id = $1
		`, sessionID, actionID, locked.targetToolAccountID, locked.targetInstallationID); err != nil {
			return fmt.Errorf("record spawn action %d on session %d: %w", actionID, sessionID, err)
		}
		attached = true
		return nil
	})
	if err != nil {
		return false, err
	}
	return attached, nil
}
