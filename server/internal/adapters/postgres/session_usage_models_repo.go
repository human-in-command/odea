package postgres

import (
	"context"
	"fmt"

	"odea/server/internal/domain"
	sessionports "odea/server/internal/ports/session"
	"odea/shared/apiv3"
)

// ListOwnerLaunchChains loads every session linked to one of sessionIDs by a
// done handoff, warm hibernations included, with its end state. Every read is
// bounded to ownerUserID.
func (r *SessionRepo) ListOwnerLaunchChains(
	ctx context.Context,
	ownerUserID int64,
	sessionIDs []int64,
) (sessionports.LaunchChains, error) {
	var out sessionports.LaunchChains
	if len(sessionIDs) == 0 {
		return out, nil
	}
	q := QuerierFromContext(ctx, r.pool)
	edges, err := q.Query(ctx, `
		WITH RECURSIVE done_handoffs AS (
			SELECT session_id AS from_id, successor_session_id AS to_id, trigger_kind
			FROM handoffs
			WHERE owner_user_id = $1 AND state = 'done' AND successor_session_id IS NOT NULL
		),
		links(a, b) AS (
			SELECT from_id, to_id FROM done_handoffs
			UNION ALL
			SELECT to_id, from_id FROM done_handoffs
		),
		chain(id) AS (
			SELECT unnest($2::bigint[])
			UNION
			SELECT l.b FROM chain c JOIN links l ON l.a = c.id
		)
		SELECT from_id, to_id, trigger_kind
		FROM done_handoffs
		WHERE from_id IN (SELECT id FROM chain)
	`, ownerUserID, sessionIDs)
	if err != nil {
		return out, fmt.Errorf("list launch chain handoffs: %w", err)
	}
	defer edges.Close()
	ids := append([]int64(nil), sessionIDs...)
	for edges.Next() {
		var e domain.UsageChainEdge
		if err := edges.Scan(&e.PredecessorID, &e.SuccessorID, &e.Trigger); err != nil {
			return out, fmt.Errorf("scan launch chain handoff: %w", err)
		}
		out.Edges = append(out.Edges, e)
		ids = append(ids, e.PredecessorID, e.SuccessorID)
	}
	if err := edges.Err(); err != nil {
		return out, fmt.Errorf("iterate launch chain handoffs: %w", err)
	}
	rows, err := q.Query(ctx, `
		SELECT s.id, s.started_at, s.ended_at, COALESCE(s.turn_failure_kind, ''),
		       EXISTS (SELECT 1 FROM handoffs h
		                WHERE h.session_id = s.id AND h.owner_user_id = $1
		                  AND h.state IN ('handoff_note', 'launch')),
		       EXISTS (SELECT 1 FROM handoffs h
		                 JOIN actions act ON act.id = h.action_id
		                WHERE h.session_id = s.id AND h.owner_user_id = $1
		                  AND h.parameters->>'credit_switch' = 'true'
		                  AND act.parameters->>'`+apiv3.ParamUnavailableCause+`' = ANY($3::text[])),
		       EXISTS (SELECT 1 FROM connector_incidents i
		                WHERE i.owner_user_id = $1 AND i.session_code = s.code
		                  AND s.code <> '' AND i.kind = $4)
		FROM sessions s
		JOIN agents a ON a.id = s.agent_id
		JOIN machines m ON m.id = a.machine_id
		WHERE s.id = ANY($2::bigint[]) AND m.owner_user_id = $1
	`, ownerUserID, ids, domain.UsageCreditCauses(), domain.IncidentKindSessionStuck)
	if err != nil {
		return out, fmt.Errorf("list launch chain sessions: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var s domain.UsageChainSession
		if err := rows.Scan(&s.ID, &s.StartedAt, &s.EndedAt, &s.TurnFailure, &s.HandoffOpen, &s.CreditSwitched, &s.Stuck); err != nil {
			return out, fmt.Errorf("scan launch chain session: %w", err)
		}
		out.Sessions = append(out.Sessions, s)
	}
	if err := rows.Err(); err != nil {
		return out, fmt.Errorf("iterate launch chain sessions: %w", err)
	}
	return out, nil
}
