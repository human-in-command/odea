package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
	uiports "odea/server/internal/ports/ui"
)

var _ uiports.UIHistoryLivesRepository = (*UIRepo)(nil)

func (r *UIRepo) ListLifeSessions(ctx context.Context, userID int64, since, until time.Time) ([]domain.LifeSession, error) {
	rows, err := r.q(ctx).Query(ctx, `
		SELECT s.id, s.code, s.started_at, s.ended_at, COALESCE(a.agent_type, ''), s.model
		FROM machines m
		JOIN agents a ON a.machine_id = m.id
		JOIN sessions s ON s.agent_id = a.id
		WHERE m.owner_user_id = $1
		  AND s.started_at < $3
		  AND (s.ended_at IS NULL OR s.ended_at >= $2)
		ORDER BY s.started_at, s.id
	`, userID, since, until)
	if err != nil {
		return nil, fmt.Errorf("list life sessions: %w", err)
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[domain.LifeSession])
}

func (r *UIRepo) ListLifeHandoffs(ctx context.Context, userID int64, sessionIDs []int64) ([]domain.LifeHandoff, error) {
	rows, err := r.q(ctx).Query(ctx, `
		SELECT h.session_id, h.trigger_kind, h.state, h.deposited_at, h.done_at, COALESCE(succ.code, ''), COALESCE(succ.id, 0)
		FROM handoffs h
		LEFT JOIN (
			sessions succ
			JOIN agents a ON a.id = succ.agent_id
			JOIN machines m ON m.id = a.machine_id AND m.owner_user_id = $1
		) ON succ.id = h.successor_session_id
		WHERE h.session_id = ANY($2::bigint[])
		  AND h.state <> 'abandoned'
		ORDER BY h.session_id, h.id
	`, userID, sessionIDs)
	if err != nil {
		return nil, fmt.Errorf("list life handoffs: %w", err)
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[domain.LifeHandoff])
}

func (r *UIRepo) ListLifeResumes(ctx context.Context, userID int64, sessionIDs []int64) ([]domain.LifeResume, error) {
	rows, err := r.q(ctx).Query(ctx, `
		SELECT s.relaunch_of, s.code, s.started_at, s.id
		FROM sessions s
		JOIN agents a ON a.id = s.agent_id
		JOIN machines m ON m.id = a.machine_id
		WHERE m.owner_user_id = $1
		  AND s.relaunch_of = ANY($2::bigint[])
		ORDER BY s.relaunch_of, s.started_at, s.id
	`, userID, sessionIDs)
	if err != nil {
		return nil, fmt.Errorf("list life resumes: %w", err)
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[domain.LifeResume])
}

func (r *UIRepo) ListLifeEfforts(ctx context.Context, sessionIDs []int64, since, until time.Time) ([]domain.LifeEffort, error) {
	rows, err := r.q(ctx).Query(ctx, `
		WITH measured AS (
			SELECT session_id, minute, reasoning
			FROM activity_minutes
			WHERE session_id = ANY($1::bigint[]) AND minute >= $2 AND minute < $3
			  AND reasoning IS NOT NULL
			UNION ALL
			SELECT wanted.id, before.minute, before.reasoning
			FROM UNNEST($1::bigint[]) AS wanted(id)
			CROSS JOIN LATERAL (
				SELECT minute, reasoning
				FROM activity_minutes
				WHERE session_id = wanted.id AND minute < $2 AND reasoning IS NOT NULL
				ORDER BY minute DESC
				LIMIT 1
			) before
		)
		SELECT session_id, minute, reasoning
		FROM (
			SELECT session_id, minute, reasoning,
			       LAG(reasoning) OVER (PARTITION BY session_id ORDER BY minute) AS previous
			FROM measured
		) changes
		WHERE previous IS DISTINCT FROM reasoning
		ORDER BY session_id, minute
	`, sessionIDs, since, until)
	if err != nil {
		return nil, fmt.Errorf("list life efforts: %w", err)
	}
	found, err := pgx.CollectRows(rows, pgx.RowToStructByPos[lifeEffortRow])
	if err != nil {
		return nil, err
	}
	out := make([]domain.LifeEffort, 0, len(found))
	for _, e := range found {
		out = append(out, domain.LifeEffort{SessionID: e.SessionID, At: e.At, Effort: e.Effort})
	}
	return out, nil
}

type lifeEffortRow struct {
	SessionID int64
	At        time.Time
	Effort    string
}
