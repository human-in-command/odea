package postgres

import (
	"context"
	"fmt"

	"odea/server/internal/domain"
)

func replacedSessions(ctx context.Context, querier Querier, crypto contentCrypto, sessionIDs []int64) (map[int64]bool, error) {
	out := make(map[int64]bool)
	if len(sessionIDs) == 0 {
		return out, nil
	}
	rows, err := querier.Query(ctx, `
		SELECT a.replaces_session_id, a.state, a.result_session_id IS NOT NULL,
		       a.result, a.content_key_id, `+actionOwnerUserIDSQL("a")+`
		FROM actions a
		WHERE a.replaces_session_id = ANY($1)
		  AND a.type = $2
	`, sessionIDs, domain.ActionTypeSessionSpawn)
	if err != nil {
		return nil, fmt.Errorf("list replacing launches: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var (
			sessionID int64
			state     domain.ActionState
			opened    bool
			result    []byte
			keyID     *string
			ownerID   int64
		)
		if err := rows.Scan(&sessionID, &state, &opened, &result, &keyID, &ownerID); err != nil {
			return nil, fmt.Errorf("scan replacing launch: %w", err)
		}
		if result, err = crypto.openActionJSON(ownerID, "result", keyID, result); err != nil {
			return nil, fmt.Errorf("open replacing launch result: %w", err)
		}
		if domain.ReplacementHolds(state, opened, result) {
			out[sessionID] = true
		}
	}
	return out, rows.Err()
}

func (r *OrchestrationRepo) ListRoleHolders(ctx context.Context, ownerUserID, threadID int64, role string) ([]domain.RoleHolder, error) {
	querier := QuerierFromContext(ctx, r.pool)
	rows, err := querier.Query(ctx, `
		SELECT DISTINCT s.id, COALESCE(s.code, ''), ag.machine_id, COALESCE(s.adapter, ''), ag.agent_type,
		       COALESCE(s.model, ''), s.tool_account_id, s.installation_id
		FROM thread_participants tp
		JOIN sessions s ON s.agent_id = tp.agent_id AND (tp.session_id IS NULL OR tp.session_id = s.id)
		JOIN agents ag ON ag.id = s.agent_id
		JOIN machines m ON m.id = ag.machine_id
		WHERE tp.thread_id = $1
		  AND m.owner_user_id = $2
		  AND s.ended_at IS NULL
		  AND s.role = $3
		ORDER BY s.id
	`, threadID, ownerUserID, role)
	if err != nil {
		return nil, fmt.Errorf("list role holders of thread %d: %w", threadID, err)
	}
	defer rows.Close()
	var (
		states []*domain.DeliverySessionState
		metas  []deliverySessionMeta
		ids    []int64
	)
	for rows.Next() {
		state := &domain.DeliverySessionState{OwnerUserID: ownerUserID}
		meta := deliverySessionMeta{state: state}
		if err := rows.Scan(&state.SessionID, &state.Code, &state.MachineID, &meta.adapter, &meta.agentType,
			&meta.model, &meta.toolAccountID, &meta.installationID); err != nil {
			return nil, fmt.Errorf("scan role holder of thread %d: %w", threadID, err)
		}
		states, metas, ids = append(states, state), append(metas, meta), append(ids, state.SessionID)
	}
	if err := rows.Err(); err != nil || len(metas) == 0 {
		return nil, err
	}
	if err := r.applyDeliveryCredit(ctx, metas); err != nil {
		return nil, fmt.Errorf("read role holders credit: %w", err)
	}
	replaced, err := replacedSessions(ctx, querier, r.crypto, ids)
	if err != nil {
		return nil, err
	}
	out := make([]domain.RoleHolder, 0, len(states))
	for _, state := range states {
		holder := domain.RoleHolder{
			SessionID: state.SessionID,
			Code:      state.Code,
			Paused:    state.CreditPaused || state.Suspended,
			Replaced:  replaced[state.SessionID],
		}
		if holder.Paused && !holder.Replaced {
			guard, err := r.GetSessionAutoHandoffGuard(ctx, holder.SessionID)
			if err != nil {
				return nil, err
			}
			holder.LaunchedByAgora = guard.LaunchedByAgora
		}
		out = append(out, holder)
	}
	return out, nil
}
