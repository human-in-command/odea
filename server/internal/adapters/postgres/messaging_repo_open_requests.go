package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"odea/server/internal/domain"
)

func (r *MessagingRepo) AutoCloseReplyRequest(
	ctx context.Context,
	replyToMessageID, agentID, sessionID int64,
	result string,
	now time.Time,
) (domain.RequestStatus, bool, error) {
	querier := QuerierFromContext(ctx, r.pool)
	var (
		rsID             int64
		threadID         int64
		storedAnswerText *string
		storedKeyID      *string
	)
	err := querier.QueryRow(ctx, `
		SELECT rs.id, msg.thread_id, rs.answer_text, rs.content_key_id
		FROM request_statuses rs
		JOIN messages msg ON msg.id = rs.message_id
		JOIN agents rcpt ON rcpt.id = rs.agent_id
		WHERE rs.message_id = $1
		  AND msg.kind = 'request'
		  AND msg.withdrawn_at IS NULL
		  AND msg.deleted_at IS NULL
		  AND rs.agent_id = $2
		  AND rcpt.agent_type NOT IN ('human', 'guest')
		  AND (rs.session_id IS NULL OR ($3::bigint > 0 AND rs.session_id = $3))
		  AND rs.done_at IS NULL
		  AND rs.closed_at IS NULL
		ORDER BY (rs.session_id IS NOT NULL) DESC, rs.id ASC
		LIMIT 1
		FOR UPDATE OF rs
	`, replyToMessageID, agentID, sessionID).Scan(&rsID, &threadID, &storedAnswerText, &storedKeyID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.RequestStatus{}, false, nil
		}
		return domain.RequestStatus{}, false, fmt.Errorf("lock open request status for reply (%d, %d): %w", replyToMessageID, agentID, err)
	}
	plainAnswerText, err := r.crypto.readOptionalContentTextPtr(domain.ThreadContentScope("request_statuses", "answer_text", threadID), storedKeyID, storedAnswerText)
	if err != nil {
		return domain.RequestStatus{}, false, fmt.Errorf("open request status %d answer_text: %w", rsID, err)
	}
	plainResult := result
	sealed, err := r.crypto.sealRequestStatusFields(threadID, &plainResult, plainAnswerText)
	if err != nil {
		return domain.RequestStatus{}, false, err
	}
	var status domain.RequestStatus
	err = querier.QueryRow(ctx, `
		UPDATE request_statuses
		SET started_at = COALESCE(started_at, $2),
		    done_at = $2,
		    result = $3,
		    answer_text = $4,
		    content_key_id = $5
		WHERE id = $1
		  AND done_at IS NULL
		  AND closed_at IS NULL
		RETURNING id, message_id, agent_id, session_id,
		          received_at, COALESCE(received_mode, ''), received_session,
		          started_at, eta_minutes, done_at, closed_at, COALESCE(closed_cause, '')
	`, rsID, now, sealed.result, sealed.answerText, sealed.keyID).Scan(
		&status.ID, &status.MessageID, &status.AgentID, &status.SessionID,
		&status.ReceivedAt, &status.ReceivedMode, &status.ReceivedSession,
		&status.StartedAt, &status.ETAMinutes, &status.DoneAt, &status.ClosedAt, &status.ClosedCause,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.RequestStatus{}, false, nil
		}
		return domain.RequestStatus{}, false, fmt.Errorf("auto-close request status %d: %w", rsID, err)
	}
	status.Result = plainResult
	return status, true, nil
}

func (r *MessagingRepo) ListOpenThreadRequestIDsForActor(
	ctx context.Context,
	threadID, agentID int64,
	sessionID *int64,
) ([]int64, error) {
	q := QuerierFromContext(ctx, r.pool)
	rows, err := q.Query(ctx, `
		SELECT DISTINCT msg.id
		FROM messages msg
		JOIN request_statuses rs ON rs.message_id = msg.id
		WHERE msg.thread_id = $1
		  AND msg.kind = 'request'
		  AND msg.deleted_at IS NULL
		  AND msg.withdrawn_at IS NULL
		  AND rs.agent_id = $2
		  AND (rs.session_id IS NULL OR ($3::bigint IS NOT NULL AND rs.session_id = $3))
		  AND `+openRequestRowSQL("msg", "rs")+`
		ORDER BY msg.id ASC
	`, threadID, agentID, sessionID)
	if err != nil {
		return nil, fmt.Errorf("list open thread requests (%d, %d): %w", threadID, agentID, err)
	}
	defer rows.Close()

	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("scan open thread request id: %w", err)
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate open thread request ids: %w", err)
	}
	return ids, nil
}
