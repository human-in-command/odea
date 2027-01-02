package postgres

import (
	"context"
	"fmt"
	"time"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func hasProtectedHandoffForRequestClosure(ctx context.Context, q Querier, sessionID int64) (bool, error) {
	var protected bool
	if err := q.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM handoffs
			WHERE session_id = $1
			  AND (
			      state IN ('hibernated', 'launch')
			      OR (state = 'handoff_note' AND deposited_at IS NOT NULL)
			      OR (state = 'done' AND successor_session_id IS NOT NULL)
			  )
		)
	`, sessionID).Scan(&protected); err != nil {
		return false, fmt.Errorf("check protected handoff for session %d: %w", sessionID, err)
	}
	return protected, nil
}

func closeEndedSessionRequests(
	ctx context.Context,
	q Querier,
	sessionID, agentID int64,
	endReason apiv3.SessionEndReason,
	now time.Time,
) error {
	if endReason == apiv3.SessionEndHandoff || endReason == apiv3.SessionEndHibernated {
		return nil
	}
	protected, err := hasProtectedHandoffForRequestClosure(ctx, q, sessionID)
	if err != nil {
		return err
	}
	if protected {
		return nil
	}
	if _, err := q.Exec(ctx, `
		UPDATE request_statuses rs
		SET closed_at = $3,
		    closed_cause = $4
		FROM messages m
		WHERE rs.message_id = m.id
		  AND m.kind = 'request'
		  AND m.deleted_at IS NULL
		  AND m.withdrawn_at IS NULL
		  AND `+openRequestRowSQL("m", "rs")+`
		  AND NOT `+keptBySeatWaitSQL+`
		  AND (
		      rs.session_id = $1
		      OR (
		          rs.agent_id = $2
		          AND rs.session_id IS NULL
		          AND EXISTS (
		              SELECT 1 FROM thread_participants tp_self
		              WHERE tp_self.thread_id = m.thread_id
		                AND tp_self.session_id = $1
		          )
		          AND NOT EXISTS (
		              SELECT 1
		              FROM thread_participants tp_other
		              LEFT JOIN sessions s_other ON s_other.id = tp_other.session_id
		              WHERE tp_other.thread_id = m.thread_id
		                AND tp_other.agent_id = $2
		                AND (
		                    tp_other.session_id IS NULL
		                    OR (
		                        tp_other.session_id <> $1
		                        AND (
		                            s_other.ended_at IS NULL
		                            OR EXISTS (
		                                SELECT 1 FROM handoffs h_other
		                                WHERE h_other.session_id = tp_other.session_id
		                                  AND (h_other.state = 'hibernated' OR (h_other.state = 'handoff_note' AND h_other.deposited_at IS NOT NULL))
		                            )
		                        )
		                    )
		                )
		          )
		      )
		  )
	`, sessionID, agentID, now, string(domain.RequestClosedCauseSessionEnded)); err != nil {
		return fmt.Errorf("close open requests for ended session %d: %w", sessionID, err)
	}
	return nil
}
