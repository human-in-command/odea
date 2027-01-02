package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

func (r *WorkerRepo) EnterForRequest(ctx context.Context, threadID, sessionID int64, now time.Time) error {
	querier := QuerierFromContext(ctx, r.pool)
	var requests []int64
	if err := eachRow(ctx, querier, func(rows pgx.Rows) error {
		var messageID int64
		err := rows.Scan(&messageID)
		requests = append(requests, messageID)
		return err
	}, `
		SELECT DISTINCT q.id
		FROM crew_threads ct
		JOIN threads t ON t.id = ct.thread_id AND t.scope = 'team' AND t.state = 'open'
		JOIN structures st ON st.id = ct.structure_id
		JOIN sessions s ON s.id = $2 AND s.ended_at IS NULL
		JOIN seat_holds h ON h.crew_id = ct.crew_id AND h.lineage_id = s.lineage_id AND h.ended_at IS NULL
		JOIN messages q ON q.thread_id = t.id AND q.kind = 'request' AND q.deleted_at IS NULL AND q.withdrawn_at IS NULL
		JOIN request_statuses rs ON rs.message_id = q.id
		JOIN agents recipient ON recipient.id = rs.agent_id AND recipient.agent_type <> 'human'
		JOIN machines m ON m.id = recipient.machine_id AND m.owner_user_id = st.owner_user_id
		WHERE ct.thread_id = $1 AND ct.plan_object = 'template' AND `+openRequestRowSQL("q", "rs")+`
		ORDER BY q.id
	`, threadID, sessionID); err != nil {
		return fmt.Errorf("list the requests that session %d takes up in thread %d: %w", sessionID, threadID, err)
	}
	if len(requests) == 0 {
		return nil
	}
	if err := enterForRequests(ctx, querier, r.crypto, requests, sessionID, now); err != nil {
		return err
	}
	return settleSessionWakes(ctx, querier, r.crypto, sessionID)
}
