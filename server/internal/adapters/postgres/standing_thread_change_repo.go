package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
	structuresports "odea/server/internal/ports/structures"
)

var _ structuresports.StandingThreadChangeRepository = (*CrewRepo)(nil)

func (r *CrewRepo) CloseStandingThreads(ctx context.Context, threadIDs []int64, line string, now time.Time) error {
	if line == "" {
		line = domain.StandingThreadClosedLine(false)
	}
	messaging := &MessagingRepo{pool: r.pool, crypto: r.crypto}
	for _, threadID := range threadIDs {
		var ownerUserID *int64
		var isClosed bool
		if err := eachRow(ctx, QuerierFromContext(ctx, r.pool), func(rows pgx.Rows) error {
			isClosed = true
			return rows.Scan(&ownerUserID)
		}, `
			UPDATE threads SET state = 'closed', closed_at = $2, closed_by = NULL, closed_reason = NULL
			WHERE id = $1 AND state = 'open'
			RETURNING owner_user_id
		`, threadID, now); err != nil {
			return fmt.Errorf("close the standing thread %d: %w", threadID, err)
		}
		if !isClosed {
			continue
		}
		if err := messaging.RevokeThreadAgentGrants(ctx, threadID, ownerUserID, now); err != nil {
			return err
		}
		if err := messaging.CancelPendingAgentInvitesForThread(ctx, threadID, now); err != nil {
			return err
		}
		if _, err := QuerierFromContext(ctx, r.pool).Exec(ctx, `DELETE FROM crew_thread_pins WHERE thread_id = $1`, threadID); err != nil {
			return fmt.Errorf("unpin the documents of closed thread %d: %w", threadID, err)
		}
		if _, err := messaging.StopActiveWakeupsForThread(ctx, threadID, "thread_closed", now); err != nil {
			return err
		}
		if err := r.tellStandingThread(ctx, threadID, ownerUserID, line,
			domain.ClosedEvent{Actor: domain.SystemEventActor()}, now); err != nil {
			return err
		}
	}
	return nil
}

func (r *CrewRepo) LeaveStandingThread(ctx context.Context, threadID int64, sessionIDs []int64, now time.Time) error {
	querier := QuerierFromContext(ctx, r.pool)
	sessionIDs, err := leavingSessions(ctx, querier, threadID, sessionIDs)
	if err != nil {
		return err
	}
	type exit struct {
		sessionID, agentID int64
		ownerUserID        *int64
		session            string
	}
	var exits []exit
	if err := eachRow(ctx, querier, func(rows pgx.Rows) error {
		var left exit
		err := rows.Scan(&left.sessionID, &left.agentID, &left.ownerUserID, &left.session)
		exits = append(exits, left)
		return err
	}, `
		WITH gone AS (
			DELETE FROM thread_participants WHERE thread_id = $1 AND session_id = ANY($2::bigint[]) RETURNING agent_id, session_id
		)
		SELECT gone.session_id, gone.agent_id, t.owner_user_id, a.name || '@' || m.name || '#' || s.code
		FROM gone JOIN threads t ON t.id = $1 JOIN sessions s ON s.id = gone.session_id
		JOIN agents a ON a.id = gone.agent_id JOIN machines m ON m.id = a.machine_id
		ORDER BY gone.session_id
	`, threadID, sessionIDs); err != nil {
		return fmt.Errorf("take the sessions %v out of thread %d: %w", sessionIDs, threadID, err)
	}
	if _, err := querier.Exec(ctx, `
		UPDATE request_statuses rs SET closed_at = $3, closed_cause = 'left_thread'
		FROM messages m
		WHERE rs.message_id = m.id AND m.thread_id = $1 AND m.kind = 'request' AND m.deleted_at IS NULL AND m.withdrawn_at IS NULL
		  AND `+openRequestRowSQL("m", "rs")+` AND rs.session_id = ANY($2::bigint[])
	`, threadID, sessionIDs, now); err != nil {
		return fmt.Errorf("close the requests of the sessions that left thread %d: %w", threadID, err)
	}
	if _, err := querier.Exec(ctx, `
		UPDATE threads SET mandate_mode = 'floating', mandate_holder = NULL, mandate_since = NULL, mandate_session = NULL
		WHERE id = $1 AND mandate_session = ANY($2::bigint[])
	`, threadID, sessionIDs); err != nil {
		return fmt.Errorf("lift the mandate of thread %d: %w", threadID, err)
	}
	for _, left := range exits {
		if err := r.tellStandingThread(ctx, threadID, left.ownerUserID, "left: "+left.session, domain.RemovedEvent{
			Actor: domain.SystemEventActor(), Cause: domain.RemoveCauseSystem, AgentID: left.agentID, SessionID: left.sessionID, Removed: left.session,
		}, now); err != nil {
			return err
		}
	}
	return nil
}

func leavingSessions(ctx context.Context, querier Querier, threadID int64, sessionIDs []int64) ([]int64, error) {
	leaving := []int64{}
	if err := eachRow(ctx, querier, func(rows pgx.Rows) error {
		var sessionID int64
		err := rows.Scan(&sessionID)
		leaving = append(leaving, sessionID)
		return err
	}, `
		SELECT named.id FROM unnest($2::bigint[]) AS named (id)
		WHERE NOT EXISTS (
			SELECT 1 FROM thread_participants present
			WHERE present.thread_id = $1 AND present.session_id = named.id AND `+thereBeforeLinkSQL("present")+`
		)
	`, threadID, sessionIDs); err != nil {
		return nil, fmt.Errorf("list which of the sessions %v leave thread %d: %w", sessionIDs, threadID, err)
	}
	return leaving, nil
}

func (r *CrewRepo) RewriteStandingThread(ctx context.Context, threadID int64, text domain.PlanThreadText, now time.Time) error {
	querier := QuerierFromContext(ctx, r.pool)
	current, err := r.crypto.loadThreadContentForUpdate(ctx, querier, threadID)
	if err != nil {
		return fmt.Errorf("read the name and goal of thread %d: %w", threadID, err)
	}
	subject, goal := current.subject, current.goal
	if text.Name != nil {
		subject = *text.Name
	}
	if text.Goal != nil {
		goal = nonEmptyStringPtr(*text.Goal)
	}
	sealed, err := r.crypto.sealThreadFields(threadID, current.ownerUserID, current.teamID, subject, goal, current.conclusion, current.humanQuote)
	if err != nil {
		return err
	}
	if _, err := querier.Exec(ctx, `
		UPDATE threads SET subject = $2, goal = $3, conclusion = $4, human_quote = $5, content_key_id = $6, search_marks = $7 WHERE id = $1
	`, threadID, sealed.subject, sealed.goal, sealed.conclusion, sealed.humanQuote, sealed.keyID, sealed.searchMarks); err != nil {
		return fmt.Errorf("rewrite the name and goal of thread %d: %w", threadID, err)
	}
	if subject != current.subject {
		if err := r.tellStandingThread(ctx, threadID, current.ownerUserID, fmt.Sprintf("Thread renamed: %q → %q.", current.subject, subject),
			domain.RenamedEvent{Actor: domain.SystemEventActor(), Old: current.subject, New: subject}, now); err != nil {
			return err
		}
	}
	former := ""
	if current.goal != nil {
		former = *current.goal
	}
	if text.Goal == nil || *text.Goal == former {
		return nil
	}
	action, line := domain.GoalActionReplace, "New goal: "+*text.Goal
	if *text.Goal == "" {
		action, line = domain.GoalActionClear, "The goal was removed."
	}
	return r.tellStandingThread(ctx, threadID, current.ownerUserID, line,
		domain.GoalEvent{Action: action, Actor: domain.SystemEventActor(), Goal: *text.Goal, Previous: former}, now)
}

func (r *CrewRepo) tellStandingThread(ctx context.Context, threadID int64, ownerUserID *int64, line string, payload domain.ThreadEvent, now time.Time) error {
	event, eventData, err := domain.EncodeEventFields(payload)
	if err != nil {
		return fmt.Errorf("encode an event of thread %d: %w", threadID, err)
	}
	_, err = insertLaunchSystemMessage(ctx, QuerierFromContext(ctx, r.pool), r.crypto, threadID, ownerUserID, nil, line, &event, event, eventData, now)
	return err
}
