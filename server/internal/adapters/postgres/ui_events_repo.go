package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
	uiports "odea/server/internal/ports/ui"
)

var _ uiports.UIEventsRepository = (*UIRepo)(nil)

// Recursion deduplicates on session_id alone: a cycle or a long relaunch chain stops once no new session appears.
// The two ways to find an action are separate branches, so each uses its own index (000028).
const SessionAncestorTeamsSQL = `
	WITH RECURSIVE ancestor_sessions(session_id) AS (
		SELECT UNNEST($1::bigint[])
		UNION
		SELECT p.parent_id
		FROM ancestor_sessions a
		CROSS JOIN LATERAL (
			SELECT act.requester_session_id AS parent_id
			FROM actions act
			WHERE act.target_session_id = a.session_id
			  AND act.requester_session_id IS NOT NULL
			  AND act.type = $2
			  AND act.state IN ('requested', 'in_progress', 'done')
			UNION
			SELECT act.requester_session_id AS parent_id
			FROM actions act
			WHERE act.result_session_id = a.session_id
			  AND act.requester_session_id IS NOT NULL
			  AND act.type = $2
			  AND act.state IN ('requested', 'in_progress', 'done')
			UNION
			SELECT s.relaunch_of AS parent_id
			FROM sessions s
			WHERE s.id = a.session_id AND s.relaunch_of IS NOT NULL
		) p
		WHERE p.parent_id IS NOT NULL
	)
	SELECT DISTINCT t.team_id
	FROM thread_participants tp
	JOIN threads t ON t.id = tp.thread_id
	WHERE t.state = 'open'
	  AND t.team_id IS NOT NULL
	  AND (
	    tp.session_id IN (SELECT session_id FROM ancestor_sessions)
	    OR (
	      tp.session_id IS NULL
	      AND tp.agent_id IN (SELECT agent_id FROM sessions WHERE id IN (SELECT session_id FROM ancestor_sessions))
	    )
	  )
`

func (r *UIRepo) GetThreadEventTargets(ctx context.Context, threadID int64) (*int64, *int64, error) {
	var (
		ownerUserID *int64
		teamID      *int64
	)
	err := r.q(ctx).QueryRow(ctx, `
		SELECT owner_user_id,
		       CASE WHEN COALESCE(team_visibility, 'team') = 'team' THEN team_id ELSE NULL END
		FROM threads
		WHERE id = $1
	`, threadID).Scan(&ownerUserID, &teamID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil, domain.ErrNotFound
		}
		return nil, nil, fmt.Errorf("get thread event targets %d: %w", threadID, err)
	}
	return ownerUserID, teamID, nil
}

func (r *UIRepo) ListThreadParticipantEventTargets(ctx context.Context, threadID int64) ([]uiports.UIThreadParticipantEventTarget, error) {
	rows, err := r.q(ctx).Query(ctx, `
		SELECT DISTINCT a.machine_id, a.user_id
		FROM thread_participants tp
		JOIN agents a ON a.id = tp.agent_id
		WHERE tp.thread_id = $1
	`, threadID)
	if err != nil {
		return nil, fmt.Errorf("list thread participant event targets %d: %w", threadID, err)
	}
	defer rows.Close()
	var out []uiports.UIThreadParticipantEventTarget
	for rows.Next() {
		var row uiports.UIThreadParticipantEventTarget
		if scanErr := rows.Scan(&row.MachineID, &row.UserID); scanErr == nil {
			out = append(out, row)
		}
	}
	return out, rows.Err()
}

func (r *UIRepo) ListSessionAncestorTeamIDs(ctx context.Context, sessionIDs []int64) ([]int64, error) {
	rows, err := r.q(ctx).Query(ctx, SessionAncestorTeamsSQL, sessionIDs, domain.ActionTypeSessionSpawn)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var teams []int64
	for rows.Next() {
		var teamID int64
		if err := rows.Scan(&teamID); err != nil {
			return nil, err
		}
		if teamID > 0 {
			teams = append(teams, teamID)
		}
	}
	return teams, rows.Err()
}
