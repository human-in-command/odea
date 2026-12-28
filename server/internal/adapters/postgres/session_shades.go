package postgres

import (
	"context"
	"fmt"

	"odea/server/internal/domain"
	sessionports "odea/server/internal/ports/session"
)

var _ sessionports.SessionShadeRepository = (*SessionRepo)(nil)

func listShades(ctx context.Context, querier Querier, userID int64, seed string, args ...any) (map[string]int, error) {
	rows, err := querier.Query(ctx, `
		SELECT s.code, s.shade_slot
		FROM sessions s
		JOIN agents a ON a.id = s.agent_id
		JOIN machines m ON m.id = a.machine_id AND m.owner_user_id = $1
		WHERE s.shade_slot IS NOT NULL AND s.id IN (`+seed+`)`, append([]any{userID}, args...)...)
	if err != nil {
		return nil, fmt.Errorf("list session shades: %w", err)
	}
	defer rows.Close()

	out := map[string]int{}
	for rows.Next() {
		var code string
		var shade int
		if err := rows.Scan(&code, &shade); err != nil {
			return nil, fmt.Errorf("scan session shade: %w", err)
		}
		out[code] = shade
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate session shades: %w", err)
	}
	return out, nil
}

func (r *SessionRepo) ListSessionShades(ctx context.Context, userID int64, sessionIDs []int64) (map[string]int, error) {
	if len(sessionIDs) == 0 {
		return nil, nil
	}
	return listShades(ctx, QuerierFromContext(ctx, r.pool), userID,
		`SELECT unnest($2::bigint[])`, sessionIDs)
}

func (r *SessionRepo) ListSessionShadesByCode(ctx context.Context, userID int64, codes []string) (map[string]int, error) {
	if len(codes) == 0 {
		return nil, nil
	}
	return listShades(ctx, QuerierFromContext(ctx, r.pool), userID,
		`SELECT id FROM sessions WHERE code = ANY($2::text[])`, codes)
}

func (r *SessionRepo) AssignSessionShade(ctx context.Context, sessionID int64) error {
	querier := QuerierFromContext(ctx, r.pool)
	if _, err := querier.Exec(ctx, `
		SELECT pg_advisory_xact_lock(hashtextextended('session_shade:' || COALESCE(m.owner_user_id, 0), 0))
		FROM sessions s
		JOIN agents a ON a.id = s.agent_id
		JOIN machines m ON m.id = a.machine_id
		WHERE s.id = $1
	`, sessionID); err != nil {
		return fmt.Errorf("lock shades for session %d: %w", sessionID, err)
	}
	used, err := listNeighborShades(ctx, querier, sessionID)
	if err != nil {
		return err
	}
	if _, err := querier.Exec(ctx, `UPDATE sessions SET shade_slot = $2 WHERE id = $1 AND shade_slot IS NULL`,
		sessionID, domain.LeastUsedSessionShade(used)); err != nil {
		return fmt.Errorf("store shade of session %d: %w", sessionID, err)
	}
	return nil
}

func listNeighborShades(ctx context.Context, querier Querier, sessionID int64) ([]int, error) {
	rows, err := querier.Query(ctx, `
		SELECT o.shade_slot
		FROM sessions me
		JOIN agents ma ON ma.id = me.agent_id
		JOIN machines mm ON mm.id = ma.machine_id
		JOIN sessions o ON o.id <> me.id AND o.ended_at IS NULL AND o.shade_slot IS NOT NULL
		JOIN agents oa ON oa.id = o.agent_id
		JOIN machines om ON om.id = oa.machine_id
		  AND om.owner_user_id IS NOT DISTINCT FROM mm.owner_user_id
		WHERE me.id = $1
		  AND (o.repository_id = me.repository_id OR oa.repo = ma.repo)`, sessionID)
	if err != nil {
		return nil, fmt.Errorf("list neighbor shades of session %d: %w", sessionID, err)
	}
	defer rows.Close()

	var used []int
	for rows.Next() {
		var shade int
		if err := rows.Scan(&shade); err != nil {
			return nil, fmt.Errorf("scan neighbor shade: %w", err)
		}
		used = append(used, shade)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate neighbor shades: %w", err)
	}
	return used, nil
}

func inheritSessionShade(ctx context.Context, querier Querier, predecessorSessionID, successorSessionID int64) error {
	if _, err := querier.Exec(ctx, `
		UPDATE sessions AS successor
		SET shade_slot = predecessor.shade_slot
		FROM sessions AS predecessor
		WHERE successor.id = $2 AND predecessor.id = $1 AND predecessor.shade_slot IS NOT NULL
	`, predecessorSessionID, successorSessionID); err != nil {
		return fmt.Errorf("inherit shade %d -> %d: %w", predecessorSessionID, successorSessionID, err)
	}
	return nil
}
