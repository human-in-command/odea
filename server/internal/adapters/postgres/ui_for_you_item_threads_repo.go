package postgres

import (
	"context"
	"fmt"

	"odea/server/internal/domain"
)

const forYouItemThreadsSQL = `
	WITH action_threads AS MATERIALIZED (
		SELECT id AS key_id, origin_thread_id AS thread_id
		FROM actions
		WHERE id = ANY($2::bigint[]) AND origin_thread_id IS NOT NULL
	),
	session_threads AS MATERIALIZED (
		SELECT DISTINCT ON (session_id) session_id AS key_id, origin_thread_id AS thread_id
		FROM (
			SELECT s.id AS session_id, a.id AS action_id, a.origin_thread_id
			FROM sessions s
			JOIN actions a ON a.id = s.spawn_action_id
			WHERE s.id = ANY($3::bigint[])
			  AND a.type = $4 AND a.origin_thread_id IS NOT NULL
			UNION ALL
			SELECT s.id AS session_id, a.id AS action_id, a.origin_thread_id
			FROM sessions s
			JOIN actions a ON a.target_session_id = s.id
			WHERE s.id = ANY($3::bigint[])
			  AND s.spawn_action_id IS NULL
			  AND a.type = $4 AND a.origin_thread_id IS NOT NULL
		) sub
		ORDER BY session_id, action_id ASC
	)
	SELECT 'action'::text, key_id, thread_id, NULL::text, NULL::text FROM action_threads
	UNION ALL
	SELECT 'session'::text, key_id, thread_id, NULL::text, NULL::text FROM session_threads
	UNION ALL
	SELECT 'thread'::text, t.id, t.id, t.subject, t.content_key_id
	FROM threads t
	WHERE t.id IN (SELECT thread_id FROM action_threads UNION SELECT thread_id FROM session_threads)
	  AND (
	      (t.scope = 'personal' AND t.owner_user_id = $1)
	      OR EXISTS (
	          SELECT 1 FROM thread_participants tp
	          JOIN agents a ON a.id = tp.agent_id
	          WHERE tp.thread_id = t.id AND a.user_id = $1
	      )
	  )
`

func (r *UIRepo) ListForYouItemThreads(ctx context.Context, userID int64, actionIDs, sessionIDs []int64) (map[int64]int64, map[int64]int64, map[int64]string, error) {
	actionThreads := make(map[int64]int64)
	sessionThreads := make(map[int64]int64)
	threadSubjects := make(map[int64]string)
	if len(actionIDs) == 0 && len(sessionIDs) == 0 {
		return actionThreads, sessionThreads, threadSubjects, nil
	}
	rows, err := r.q(ctx).Query(ctx, forYouItemThreadsSQL, userID, actionIDs, sessionIDs, domain.ActionTypeSessionSpawn)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("list for-you item threads: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var (
			kind           string
			key, thread    int64
			subject, keyID *string
		)
		if err := rows.Scan(&kind, &key, &thread, &subject, &keyID); err != nil {
			return nil, nil, nil, fmt.Errorf("scan for-you item thread: %w", err)
		}
		switch kind {
		case "action":
			actionThreads[key] = thread
		case "session":
			sessionThreads[key] = thread
		default:
			plain, err := r.crypto.readThreadText(thread, "subject", keyID, derefText(subject))
			if err != nil {
				return nil, nil, nil, fmt.Errorf("open thread %d subject: %w", thread, err)
			}
			threadSubjects[thread] = plain
		}
	}
	if err := rows.Err(); err != nil {
		return nil, nil, nil, fmt.Errorf("iterate for-you item threads: %w", err)
	}
	return actionThreads, sessionThreads, threadSubjects, nil
}
