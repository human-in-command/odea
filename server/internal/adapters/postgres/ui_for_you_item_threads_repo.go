package postgres

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
)

func (r *UIRepo) ListForYouItemThreads(ctx context.Context, userID int64, actionIDs, sessionIDs []int64) (map[int64]int64, map[int64]int64, map[int64]string, error) {
	actionThreads := make(map[int64]int64)
	sessionThreads := make(map[int64]int64)
	threadSubjects := make(map[int64]string)
	candidates := make(map[int64]struct{})
	if len(actionIDs) > 0 {
		rows, err := r.q(ctx).Query(ctx, `
			SELECT id, origin_thread_id
			FROM actions
			WHERE id = ANY($1::bigint[]) AND origin_thread_id IS NOT NULL
		`, actionIDs)
		if err != nil {
			return nil, nil, nil, fmt.Errorf("list for-you action threads: %w", err)
		}
		if err := scanThreadIDPairs(rows, actionThreads, candidates); err != nil {
			return nil, nil, nil, fmt.Errorf("scan for-you action threads: %w", err)
		}
	}
	if len(sessionIDs) > 0 {
		rows, err := r.q(ctx).Query(ctx, `
			SELECT DISTINCT ON (session_id) session_id, origin_thread_id
			FROM (
				SELECT s.id AS session_id, a.id AS action_id, a.origin_thread_id
				FROM sessions s
				JOIN actions a ON a.id = s.spawn_action_id
				WHERE s.id = ANY($1::bigint[])
				  AND a.type = $2 AND a.origin_thread_id IS NOT NULL
				UNION ALL
				SELECT s.id AS session_id, a.id AS action_id, a.origin_thread_id
				FROM sessions s
				JOIN actions a ON a.target_session_id = s.id
				WHERE s.id = ANY($1::bigint[])
				  AND s.spawn_action_id IS NULL
				  AND a.type = $2 AND a.origin_thread_id IS NOT NULL
			) sub
			ORDER BY session_id, action_id ASC
		`, sessionIDs, domain.ActionTypeSessionSpawn)
		if err != nil {
			return nil, nil, nil, fmt.Errorf("list for-you session threads: %w", err)
		}
		if err := scanThreadIDPairs(rows, sessionThreads, candidates); err != nil {
			return nil, nil, nil, fmt.Errorf("scan for-you session threads: %w", err)
		}
	}
	if len(candidates) == 0 {
		return actionThreads, sessionThreads, threadSubjects, nil
	}
	ids := make([]int64, 0, len(candidates))
	for id := range candidates {
		ids = append(ids, id)
	}
	rows, err := r.q(ctx).Query(ctx, `
		SELECT t.id, t.subject, t.content_key_id
		FROM threads t
		WHERE t.id = ANY($2::bigint[])
		  AND (
		      (t.scope = 'personal' AND t.owner_user_id = $1)
		      OR EXISTS (
		          SELECT 1 FROM thread_participants tp
		          JOIN agents a ON a.id = tp.agent_id
		          WHERE tp.thread_id = t.id AND a.user_id = $1
		      )
		  )
	`, userID, ids)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("list for-you readable threads: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var (
			id      int64
			subject string
			keyID   *string
		)
		if err := rows.Scan(&id, &subject, &keyID); err != nil {
			return nil, nil, nil, fmt.Errorf("scan for-you readable thread: %w", err)
		}
		if subject, err = r.crypto.readThreadText(id, "subject", keyID, subject); err != nil {
			return nil, nil, nil, fmt.Errorf("open thread %d subject: %w", id, err)
		}
		threadSubjects[id] = subject
	}
	if err := rows.Err(); err != nil {
		return nil, nil, nil, fmt.Errorf("iterate for-you readable threads: %w", err)
	}
	return actionThreads, sessionThreads, threadSubjects, nil
}

func scanThreadIDPairs(rows pgx.Rows, dst map[int64]int64, candidates map[int64]struct{}) error {
	defer rows.Close()
	for rows.Next() {
		var key, thread int64
		if err := rows.Scan(&key, &thread); err != nil {
			return err
		}
		dst[key] = thread
		candidates[thread] = struct{}{}
	}
	return rows.Err()
}
