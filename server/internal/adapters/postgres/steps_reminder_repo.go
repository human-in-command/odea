package postgres

import (
	"context"
	"fmt"
	"time"

	"odea/server/internal/domain"
	messagingports "odea/server/internal/ports/messaging"
)

var _ messagingports.StepsReminderRepository = (*MessagingRepo)(nil)

func (r *MessagingRepo) LastThreadStepsUpdate(ctx context.Context, threadID int64) (*time.Time, error) {
	var last *time.Time
	err := QuerierFromContext(ctx, r.pool).QueryRow(ctx,
		`SELECT MAX(updated_at) FROM thread_steps WHERE thread_id = $1`, threadID).Scan(&last)
	if err != nil {
		return nil, fmt.Errorf("read the last steps update of thread %d: %w", threadID, err)
	}
	return last, nil
}

func (r *MessagingRepo) HasDelegatedSessionEndedSince(ctx context.Context, threadID int64, since time.Time) (bool, error) {
	var ended bool
	err := QuerierFromContext(ctx, r.pool).QueryRow(ctx, `
		WITH RECURSIVE delegated(sid) AS (
			SELECT s.id
			FROM actions a
			JOIN sessions s ON s.spawn_action_id = a.id
			WHERE a.type = $2
			  AND s.relaunch_of IS NULL
			  AND NOT EXISTS (SELECT 1 FROM handoffs h WHERE h.action_id = a.id)
			  AND (a.origin_thread_id = $1 OR a.launched_from_thread_id = $1)
			UNION
			SELECT next.id
			FROM delegated d
			CROSS JOIN LATERAL (
				SELECT r.id FROM sessions r WHERE r.relaunch_of = d.sid
				UNION ALL
				SELECT h.successor_session_id FROM handoffs h
				WHERE h.session_id = d.sid AND h.successor_session_id IS NOT NULL
			) next
		)
		SELECT EXISTS (
			SELECT 1
			FROM delegated d
			JOIN sessions s ON s.id = d.sid
			WHERE s.ended_at > $3
			  AND NOT EXISTS (SELECT 1 FROM sessions r WHERE r.relaunch_of = s.id)
			  AND NOT EXISTS (SELECT 1 FROM handoffs h WHERE h.session_id = s.id AND h.state <> $4)
		)
	`, threadID, domain.ActionTypeSessionSpawn, since, domain.HandoffStateAbandoned).Scan(&ended)
	if err != nil {
		return false, fmt.Errorf("read the delegated sessions of thread %d: %w", threadID, err)
	}
	return ended, nil
}

func (r *MessagingRepo) HasStepsReminderSince(ctx context.Context, threadID, sessionID int64, since time.Time) (bool, error) {
	var reminded bool
	err := QuerierFromContext(ctx, r.pool).QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM conduct_events
			WHERE session_id = $1 AND rule = $2 AND outcome = $3 AND thread_id = $4 AND at >= $5
		)
	`, sessionID, string(domain.ConductRuleStepsStale), domain.ConductOutcomeReminded, threadID, since).Scan(&reminded)
	if err != nil {
		return false, fmt.Errorf("read the steps reminders of thread %d: %w", threadID, err)
	}
	return reminded, nil
}
