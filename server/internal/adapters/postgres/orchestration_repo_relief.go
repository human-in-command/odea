package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
)

const unworkedReliefSuccessorSQL = `EXISTS (SELECT 1 FROM handoffs relief
	WHERE relief.successor_session_id = $1 AND relief.state = 'done' AND relief.credit_switch)
	AND NOT EXISTS (SELECT 1 FROM messages written WHERE written.author_session = $1 AND written.kind <> 'system')`

func (r *OrchestrationRepo) FindReliefSuccessorByKey(ctx context.Context, machineID int64, sessionKey string) (int64, error) {
	var sessionID int64
	err := QuerierFromContext(ctx, r.pool).QueryRow(ctx, `
		SELECT s.id FROM sessions s
		JOIN agents a ON a.id = s.agent_id
		JOIN handoffs relief ON relief.successor_session_id = s.id AND relief.state = 'done' AND relief.credit_switch
		WHERE a.machine_id = $1 AND s.session_key = $2
		ORDER BY s.id DESC
		LIMIT 1
	`, machineID, sessionKey).Scan(&sessionID)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, domain.ErrNotFound
	}
	if err != nil {
		return 0, fmt.Errorf("find relief successor of machine %d: %w", machineID, err)
	}
	return sessionID, nil
}

func (r *OrchestrationRepo) RepointHandoffLaunch(ctx context.Context, handoffID, actionID int64, now time.Time) error {
	tag, err := QuerierFromContext(ctx, r.pool).Exec(ctx, `
		UPDATE handoffs SET action_id = $2, due_at = $3
		WHERE id = $1 AND state = 'launch'
	`, handoffID, actionID, now.Add(15*time.Minute))
	if err != nil {
		return fmt.Errorf("repoint handoff %d to action %d: %w", handoffID, actionID, err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrConflict
	}
	return nil
}

func isRefusedReliefBeingReplaced(ctx context.Context, q Querier, sessionID int64) (bool, error) {
	var replaced bool
	if err := q.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM handoffs next
			WHERE next.session_id = $1 AND next.state = 'launch' AND next.credit_switch)
			AND `+unworkedReliefSuccessorSQL, sessionID).Scan(&replaced); err != nil {
		return false, fmt.Errorf("check pending replacement of session %d: %w", sessionID, err)
	}
	return replaced, nil
}

var leftReliefThreadsSQL = `
	SELECT t.id, 'member', t.owner_user_id, t.team_id,
	       CASE
	           WHEN ` + leftLinkedThreadUnapprovedSQL + ` THEN GREATEST(
	               received.received_upto, CASE WHEN received.received_upto > 0 THEN 0 ELSE (SELECT COALESCE(MAX(shown.id), 0) FROM messages shown WHERE shown.thread_id = t.id) END
	           ) + 1
	           WHEN t.owner_user_id = (SELECT m.owner_user_id FROM agents a JOIN machines m ON m.id = a.machine_id WHERE a.id = $2) THEN 0
	           WHEN received.received_upto > 0 OR received.left_quiet THEN received.received_upto
	           ELSE (SELECT COALESCE(MAX(shown.id), 0) + 1 FROM messages shown WHERE shown.thread_id = t.id)
	       END,
	       COALESCE(t.created_by, 0), t.created_session, t.mandate_holder, t.mandate_session,
	       EXISTS (SELECT 1 FROM thread_participants other WHERE other.thread_id = t.id AND other.agent_id = $2)
	FROM thread_receipts received
	JOIN threads t ON t.id = received.thread_id
	WHERE received.session_id = $1 AND t.state = 'open' AND t.archived_at IS NULL
	  AND NOT EXISTS (SELECT 1 FROM thread_participants gone WHERE gone.thread_id = t.id AND gone.session_id = $1)
	  AND NOT ` + outsideReservedThreadSQL("t.id", "$2::bigint") + `
	  AND ` + unworkedReliefSuccessorSQL

func scanHandoffOpenThreads(rows pgx.Rows) ([]handoffOpenThreadRow, error) {
	defer rows.Close()
	var threads []handoffOpenThreadRow
	for rows.Next() {
		var ot handoffOpenThreadRow
		if err := rows.Scan(
			&ot.threadID, &ot.role, &ot.ownerID, &ot.teamID, &ot.readsFrom,
			&ot.createdBy, &ot.createdSession, &ot.mandateHolder, &ot.mandateSession,
			&ot.predAgentStillIn,
		); err != nil {
			return nil, fmt.Errorf("scan predecessor open thread: %w", err)
		}
		if strings.TrimSpace(ot.role) == "" {
			ot.role = "member"
		}
		threads = append(threads, ot)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate predecessor open threads: %w", err)
	}
	return threads, nil
}
