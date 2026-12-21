package postgres

import (
	"context"
	"fmt"

	"odea/server/internal/domain"
	sessionports "odea/server/internal/ports/session"
)

// ListSessionLineage loads every completed handoff chain that touches one of
// sessionIDs, walking predecessors and successors, with the sessions on it.
// Warm hibernations are not handoffs and never extend a chain.
func (r *SessionRepo) ListSessionLineage(
	ctx context.Context,
	ownerUserID int64,
	sessionIDs []int64,
) (sessionports.SessionLineageData, error) {
	var out sessionports.SessionLineageData
	if len(sessionIDs) == 0 {
		return out, nil
	}
	q := QuerierFromContext(ctx, r.pool)
	edges, err := q.Query(ctx, `
		WITH RECURSIVE chain(id) AS (
			SELECT unnest($2::bigint[])
			UNION
			SELECT next.id
			FROM chain c
			CROSS JOIN LATERAL (
				SELECT h.successor_session_id AS id
				FROM handoffs h
				WHERE h.session_id = c.id
				  AND h.owner_user_id = $1 AND h.state = 'done'
				  AND h.successor_session_id IS NOT NULL AND h.trigger_kind <> 'hibernate'
				UNION ALL
				SELECT h.session_id AS id
				FROM handoffs h
				WHERE h.successor_session_id = c.id
				  AND h.owner_user_id = $1 AND h.state = 'done'
				  AND h.successor_session_id IS NOT NULL AND h.trigger_kind <> 'hibernate'
			) next
		)
		SELECT h.session_id, h.successor_session_id, h.trigger_kind, h.requested_at, h.done_at
		FROM handoffs h
		WHERE h.owner_user_id = $1 AND h.state = 'done'
		  AND h.successor_session_id IS NOT NULL AND h.trigger_kind <> 'hibernate'
		  AND h.done_at IS NOT NULL
		  AND h.session_id IN (SELECT id FROM chain)
		  AND h.successor_session_id IN (SELECT id FROM chain)
		ORDER BY h.done_at, h.id
	`, ownerUserID, sessionIDs)
	if err != nil {
		return out, fmt.Errorf("list handoff lineage edges: %w", err)
	}
	defer edges.Close()
	var ids []int64
	seen := map[int64]struct{}{}
	for edges.Next() {
		var e sessionports.HandoffLineageEdge
		if err := edges.Scan(&e.PredecessorID, &e.SuccessorID, &e.TriggerKind, &e.RequestedAt, &e.DoneAt); err != nil {
			return out, fmt.Errorf("scan handoff lineage edge: %w", err)
		}
		e.RequestedAt, e.DoneAt = e.RequestedAt.UTC(), e.DoneAt.UTC()
		out.Edges = append(out.Edges, e)
		for _, id := range []int64{e.PredecessorID, e.SuccessorID} {
			if _, ok := seen[id]; !ok {
				seen[id] = struct{}{}
				ids = append(ids, id)
			}
		}
	}
	if err := edges.Err(); err != nil {
		return out, fmt.Errorf("iterate handoff lineage edges: %w", err)
	}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := q.Query(ctx, `
		SELECT s.id, COALESCE(s.code, ''), COALESCE(s.role, ''),
		       COALESCE(NULLIF(s.adapter, ''), a.agent_type), s.model,
		       COALESCE(NULLIF(ta.billing_tier_override, ''), COALESCE(ta.billing_tier, '')),
		       COALESCE(ta.label, ''), s.started_at, s.ended_at
		FROM sessions s
		JOIN agents a ON a.id = s.agent_id
		JOIN machines m ON m.id = a.machine_id
		LEFT JOIN tool_accounts ta ON ta.id = s.tool_account_id
		WHERE s.id = ANY($2::bigint[]) AND m.owner_user_id = $1
	`, ownerUserID, ids)
	if err != nil {
		return out, fmt.Errorf("list lineage sessions: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var row sessionports.LineageSessionRow
		var tier string
		if err := rows.Scan(&row.ID, &row.Code, &row.Role, &row.Tool, &row.Model, &tier, &row.AccountLabel, &row.StartedAt, &row.EndedAt); err != nil {
			return out, fmt.Errorf("scan lineage session: %w", err)
		}
		row.BillingTier = domain.BillingTier(tier)
		out.Sessions = append(out.Sessions, row)
	}
	if err := rows.Err(); err != nil {
		return out, fmt.Errorf("iterate lineage sessions: %w", err)
	}
	return out, nil
}
