package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
	workerports "odea/server/internal/ports/worker"
)

var _ workerports.ParentOutageRepository = (*WorkerRepo)(nil)

func (r *WorkerRepo) ResolveLiveParentSession(ctx context.Context, parentSessionID int64) (*workerports.ParentOutageTarget, error) {
	if parentSessionID <= 0 {
		return nil, nil
	}
	q := QuerierFromContext(ctx, r.pool)
	var target workerports.ParentOutageTarget
	err := q.QueryRow(ctx, `
		WITH RECURSIVE chain(session_id, depth) AS (
			SELECT $1::bigint, 0
			UNION
			SELECT h.successor_session_id, c.depth + 1
			FROM chain c
			JOIN handoffs h ON h.session_id = c.session_id
			WHERE h.successor_session_id IS NOT NULL
			  AND c.depth < $2
		)
		SELECT s.id, s.agent_id, m.id, m.owner_user_id
		FROM chain c
		JOIN sessions s ON s.id = c.session_id
		JOIN agents a ON a.id = s.agent_id
		JOIN machines m ON m.id = a.machine_id
		WHERE s.ended_at IS NULL
		  AND m.retired_at IS NULL
		  AND a.agent_type <> 'human'
		ORDER BY c.depth DESC, s.id DESC
		LIMIT 1
	`, parentSessionID, domain.RelayLineageMaxDepth).Scan(&target.SessionID, &target.AgentID, &target.MachineID, &target.OwnerUserID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("resolve live parent session %d: %w", parentSessionID, err)
	}
	return &target, nil
}

func (r *WorkerRepo) ClaimParentOutageEpisode(ctx context.Context, childSessionID int64, episodeKey string) (bool, error) {
	q := QuerierFromContext(ctx, r.pool)
	tag, err := q.Exec(ctx, `
		UPDATE sessions
		SET parent_outage_episode = $2
		WHERE id = $1
		  AND ended_at IS NULL
		  AND COALESCE(parent_outage_episode, '') <> $2
	`, childSessionID, episodeKey)
	if err != nil {
		return false, fmt.Errorf("claim parent outage episode for session %d: %w", childSessionID, err)
	}
	return tag.RowsAffected() > 0, nil
}

func (r *WorkerRepo) ClearRecoveredParentOutageEpisodes(ctx context.Context, ownerUserID int64, stillBlockedSessionIDs []int64) error {
	q := QuerierFromContext(ctx, r.pool)
	ids := stillBlockedSessionIDs
	if ids == nil {
		ids = []int64{}
	}
	if _, err := q.Exec(ctx, `
		UPDATE sessions s
		SET parent_outage_episode = NULL
		FROM agents a, machines m
		WHERE s.agent_id = a.id
		  AND a.machine_id = m.id
		  AND m.owner_user_id = $1
		  AND s.parent_outage_episode IS NOT NULL
		  AND NOT (s.id = ANY($2::bigint[]))
	`, ownerUserID, ids); err != nil {
		return fmt.Errorf("clear recovered parent outage episodes for owner %d: %w", ownerUserID, err)
	}
	return nil
}
