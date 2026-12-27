package postgres

import (
	"context"
	"fmt"

	"odea/server/internal/domain"
)

func listTakeoverChains(ctx context.Context, q Querier, userID int64, seed string, args ...any) ([]domain.SessionTakeover, error) {
	rows, err := q.Query(ctx, `
		WITH RECURSIVE seed(id) AS (`+seed+`),
		link(handoff_id, successor_id, previous_id) AS (
			SELECT h.id, h.successor_session_id, h.session_id
			FROM handoffs h
			WHERE h.successor_session_id IN (SELECT id FROM seed)
			UNION
			SELECT h.id, h.successor_session_id, h.session_id
			FROM link l
			JOIN handoffs h ON h.successor_session_id = l.previous_id
		)
		SELECT l.successor_id, ss.code, ps.id, ps.code, COALESCE(NULLIF(ps.role, ''), ps.code), a.repo
		FROM link l
		JOIN sessions ss ON ss.id = l.successor_id
		JOIN sessions ps ON ps.id = l.previous_id
		JOIN agents a ON a.id = ps.agent_id
		JOIN machines pm ON pm.id = a.machine_id AND pm.owner_user_id = $1
		JOIN agents sa ON sa.id = ss.agent_id
		JOIN machines sm ON sm.id = sa.machine_id AND sm.owner_user_id = $1
		ORDER BY l.handoff_id DESC
	`, append([]any{userID}, args...)...)
	if err != nil {
		return nil, fmt.Errorf("list takeover chains: %w", err)
	}
	defer rows.Close()

	var out []domain.SessionTakeover
	for rows.Next() {
		var t domain.SessionTakeover
		if err := rows.Scan(&t.SuccessorID, &t.SuccessorCode, &t.PreviousID, &t.PreviousCode, &t.PreviousName, &t.PreviousRepo); err != nil {
			return nil, fmt.Errorf("scan takeover chain: %w", err)
		}
		out = append(out, t)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate takeover chains: %w", err)
	}
	return out, nil
}
