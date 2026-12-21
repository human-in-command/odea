package postgres

import (
	"context"

	messagingports "odea/server/internal/ports/messaging"
)

var _ messagingports.ThreadIdentityLookupRepository = (*MessagingRepo)(nil)

func (r *MessagingRepo) ListAgentIdentityRows(ctx context.Context, agentIDs []int64) ([]messagingports.AgentIdentityRaw, error) {
	rows, err := QuerierFromContext(ctx, r.pool).Query(ctx, `
			SELECT a.id,
			       CASE
			         WHEN a.agent_type IN ('human', 'humain') THEN COALESCE(NULLIF(u.display_name, ''), a.name)
			         WHEN a.agent_type IN ('guest', 'invite') THEN COALESCE(NULLIF(gw.name, ''), a.name)
			         ELSE a.name
			       END,
			       CASE
			         WHEN a.agent_type IN ('human', 'humain') THEN COALESCE(NULLIF(u.display_name, ''), a.name)
			         WHEN a.agent_type IN ('guest', 'invite') THEN COALESCE(NULLIF(gw.name, ''), '')
			         ELSE ''
			       END,
			       m.name, a.agent_type, COALESCE(NULLIF(a.repo, ''), 'aucun'),
			       CASE WHEN a.agent_type IN ('human', 'humain') THEN a.name || '@odea' ELSE a.name || '@' || m.name END,
			       COALESCE(a.user_id, m.owner_user_id, 0),
			       COALESCE(NULLIF(ou.display_name, ''), ou.login, '')
			FROM agents a
			JOIN machines m ON m.id = a.machine_id
			LEFT JOIN users u ON u.id = a.user_id
			LEFT JOIN users ou ON ou.id = m.owner_user_id
			LEFT JOIN LATERAL (
				SELECT g.name
				FROM gateways g
				WHERE g.agent_id = a.id
				ORDER BY g.id DESC
				LIMIT 1
			) gw ON TRUE
			WHERE a.id = ANY($1::bigint[])
		`, agentIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []messagingports.AgentIdentityRaw
	for rows.Next() {
		var row messagingports.AgentIdentityRaw
		if err := rows.Scan(&row.AgentID, &row.Name, &row.DisplayName, &row.Machine, &row.AgentType, &row.Repo, &row.Handle, &row.OwnerUserID, &row.OwnerDisplayName); err == nil {
			out = append(out, row)
		}
	}
	return out, nil
}

func (r *MessagingRepo) ListSessionRuntimeRows(ctx context.Context, sessionIDs []int64) ([]messagingports.SessionRuntimeRaw, error) {
	rows, err := QuerierFromContext(ctx, r.pool).Query(ctx, `
			SELECT s.id, COALESCE(s.code, ''), COALESCE(s.role, ''),
			       a.machine_id, a.agent_type,
			       s.ended_at, s.last_seen_at, s.model, s.reasoning,
			       COALESCE(sd.deliverer, s.deliverer), s.deliverer_at, COALESCE(sd.heartbeat_at, s.deliverer_at),
			       s.capabilities,
			       sm.context_used, sm.context_max, sm.nature, sm.metric_state, sm.metric_reason, sm.measured_at, sm.measured_for,
			       COALESCE(s.delivery_blocked, ''), s.tool_account_id, COALESCE(ta.provider, ''), COALESCE(ta.label, '')
			FROM sessions s
			JOIN agents a ON a.id = s.agent_id
			LEFT JOIN tool_accounts ta ON ta.id = s.tool_account_id
			LEFT JOIN session_deliverers sd ON sd.session_id = s.id
			LEFT JOIN session_metrics sm ON sm.session_id = s.id
			WHERE s.id = ANY($1::bigint[])
		`, sessionIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []messagingports.SessionRuntimeRaw
	for rows.Next() {
		var sr messagingports.SessionRuntimeRaw
		if err := rows.Scan(
			&sr.ID, &sr.Code, &sr.Role,
			&sr.MachineID, &sr.AgentType,
			&sr.EndedAt, &sr.LastSeenAt, &sr.Model, &sr.Reasoning,
			&sr.Deliverer, &sr.DelivererAt, &sr.HeartbeatAt,
			&sr.Caps,
			&sr.CtxUsed, &sr.CtxMax, &sr.MNature, &sr.MState, &sr.MReason, &sr.MMeasuredAt, &sr.MMeasuredFor,
			&sr.DeliveryBlocked, &sr.ToolAccountID, &sr.Provider, &sr.AccountLabel,
		); err == nil {
			out = append(out, sr)
		}
	}
	return out, nil
}

func (r *MessagingRepo) ListSessionListRows(ctx context.Context, sessionIDs []int64) ([]messagingports.SessionListRaw, error) {
	rows, err := QuerierFromContext(ctx, r.pool).Query(ctx, `
			SELECT s.id, COALESCE(s.code, ''), COALESCE(s.role, ''), s.model, s.tool_account_id, COALESCE(ta.provider, ''), COALESCE(ta.label, '')
			FROM sessions s
			LEFT JOIN tool_accounts ta ON ta.id = s.tool_account_id
			WHERE s.id = ANY($1::bigint[])
		`, sessionIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []messagingports.SessionListRaw
	for rows.Next() {
		var sr messagingports.SessionListRaw
		if err := rows.Scan(&sr.ID, &sr.Code, &sr.Role, &sr.Model, &sr.ToolAccountID, &sr.Provider, &sr.AccountLabel); err == nil {
			out = append(out, sr)
		}
	}
	return out, nil
}
