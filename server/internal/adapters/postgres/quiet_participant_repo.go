package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
	handoffports "odea/server/internal/ports/handoff"
)

var _ handoffports.SleepingParticipationRepository = (*OrchestrationRepo)(nil)

type quietCalls struct {
	holdOthers bool
	messageIDs []int64
}

type quietCall struct {
	sessionID int64
	threadID  int64
	messageID int64
}

var quietMessageFactsSQL = `
	SELECT s.id, COALESCE(s.lineage_id, 0), s.agent_id, m.thread_id, m.id, m.kind, COALESCE(m.event, ''), m.event_data, m.content_key_id,
	       fact.from_owner, fact.request_to_it, fact.answer_to_it, tp.woken_for_seat, ` + seatColleagueTakesSQL + `
	FROM sessions s
	JOIN agents sa ON sa.id = s.agent_id
	JOIN machines sm ON sm.id = sa.machine_id
	JOIN thread_participants tp ON tp.agent_id = s.agent_id
	     AND (tp.session_id IS NULL OR tp.session_id = s.id)
	     AND NOT tp.woken_by_all
	LEFT JOIN thread_receipts tr ON tr.session_id = s.id AND tr.thread_id = tp.thread_id
	JOIN threads th ON th.id = tp.thread_id
	JOIN messages m ON m.thread_id = tp.thread_id
	     AND m.id > GREATEST(tp.reads_from - 1, COALESCE(tr.received_upto, 0))
	CROSS JOIN LATERAL (
	    SELECT EXISTS (
	               SELECT 1 FROM agents author
	               LEFT JOIN machines author_machine ON author_machine.id = author.machine_id
	               WHERE author.id = m.author_agent
	                 AND author.agent_type = 'human'
	                 AND COALESCE(author.user_id, author_machine.owner_user_id) IN (th.owner_user_id, COALESCE(sa.user_id, sm.owner_user_id))
	           ) AS from_owner,
	           m.withdrawn_at IS NULL AND EXISTS (
	               SELECT 1 FROM request_statuses rs
	               WHERE rs.message_id = m.id
	                 AND rs.agent_id = s.agent_id
	                 AND (rs.session_id IS NULL OR rs.session_id = s.id)
	                 AND rs.done_at IS NULL
	                 AND rs.closed_at IS NULL
	           ) AS request_to_it,
	           NOT m.reply_to_defaulted AND EXISTS (
	               SELECT 1 FROM messages parent
	               JOIN sessions asking ON asking.id = parent.author_session
	               WHERE parent.id = m.reply_to
	                 AND (asking.id = s.id OR asking.lineage_id = s.lineage_id)
	           ) AS answer_to_it
	) fact
	WHERE s.id = ANY($1::bigint[])
	  AND m.deleted_at IS NULL
	  AND m.archived_at IS NULL
	  AND NOT m.silent
	  AND COALESCE(m.author_session, 0) <> s.id
	  AND COALESCE(m.caused_by_session, 0) <> s.id
	  AND (m.kind = 'system' OR tp.woken_for_seat OR fact.from_owner OR fact.request_to_it OR fact.answer_to_it)
	ORDER BY s.id, m.id
`

func listQuietCalls(ctx context.Context, querier Querier, crypto contentCrypto, sessionIDs []int64) ([]quietCall, error) {
	if len(sessionIDs) == 0 {
		return nil, nil
	}
	rows, err := querier.Query(ctx, quietMessageFactsSQL, sessionIDs, domain.ActionTypeSessionTerminate)
	if err != nil {
		return nil, fmt.Errorf("list messages calling quiet participants: %w", err)
	}
	type candidate struct {
		call    quietCall
		agentID int64
		facts   domain.QuietMessageFacts
	}
	var candidates []candidate
	for rows.Next() {
		var (
			read  candidate
			kind  string
			keyID *string
		)
		if err := rows.Scan(
			&read.call.sessionID, &read.facts.SessionLineageID, &read.agentID, &read.call.threadID, &read.call.messageID, &kind,
			&read.facts.Event, &read.facts.EventData, &keyID,
			&read.facts.IsFromOwner, &read.facts.IsRequestToIt, &read.facts.IsAnswerToIt,
			&read.facts.IsWokenForSeat, &read.facts.IsLeftToColleague,
		); err != nil {
			rows.Close()
			return nil, fmt.Errorf("scan message calling a quiet participant: %w", err)
		}
		read.facts.IsSystem = kind == domain.MessageKindSystem
		if read.facts.EventData, err = crypto.openMessageEventData(read.call.threadID, keyID, read.facts.EventData); err != nil {
			rows.Close()
			return nil, err
		}
		candidates = append(candidates, read)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate messages calling quiet participants: %w", err)
	}

	var calls []quietCall
	for _, read := range candidates {
		if read.facts.IsAimedAtIt, err = isFeedbackForSession(ctx, querier, read.facts, read.agentID, read.call.sessionID); err != nil {
			return nil, err
		}
		if read.facts.CallsParticipant() {
			calls = append(calls, read.call)
		}
	}
	return calls, nil
}

func isFeedbackForSession(ctx context.Context, querier Querier, facts domain.QuietMessageFacts, agentID, sessionID int64) (bool, error) {
	recipients := domain.FeedbackRecipientsOf(facts.Event, facts.EventData)
	if len(recipients) == 0 {
		return true, nil
	}
	line, err := replacedSessionLine(ctx, querier, sessionID)
	if err != nil {
		return false, err
	}
	return domain.FeedbackReaches(recipients, agentID, line), nil
}

func (r *OrchestrationRepo) readQuietCalls(ctx context.Context, querier Querier, state domain.DeliverySessionState) (quietCalls, error) {
	var isQuietSomewhere bool
	if err := querier.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM thread_participants tp
			WHERE `+participationOfSQL("$1", "$2")+` AND NOT tp.woken_by_all
		)
	`, state.AgentID, state.SessionID).Scan(&isQuietSomewhere); err != nil {
		return quietCalls{}, fmt.Errorf("read quiet participations of session %d: %w", state.SessionID, err)
	}
	if !isQuietSomewhere {
		return quietCalls{}, nil
	}
	calls, err := listQuietCalls(ctx, querier, r.crypto, []int64{state.SessionID})
	if err != nil {
		return quietCalls{}, err
	}
	held := quietCalls{holdOthers: true, messageIDs: make([]int64, 0, len(calls))}
	for _, call := range calls {
		held.messageIDs = append(held.messageIDs, call.messageID)
	}
	return held, nil
}

func calledParticipationSQL(session, message, sessions, messages string) string {
	return `(tp.woken_by_all OR EXISTS (
		      SELECT 1 FROM unnest(` + sessions + `::bigint[], ` + messages + `::bigint[]) AS called(session_id, message_id)
		      WHERE called.session_id = ` + session + ` AND called.message_id = ` + message + `
		  ))`
}

func listLiveQuietCalls(ctx context.Context, querier Querier, crypto contentCrypto) (sessions, messages []int64, err error) {
	rows, err := querier.Query(ctx, `
		SELECT DISTINCT s.id
		FROM thread_participants tp
		JOIN sessions s ON s.agent_id = tp.agent_id AND (tp.session_id IS NULL OR tp.session_id = s.id)
		WHERE NOT tp.woken_by_all AND s.ended_at IS NULL
	`)
	if err != nil {
		return nil, nil, fmt.Errorf("list live quiet sessions: %w", err)
	}
	quiet, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err != nil {
		return nil, nil, fmt.Errorf("read live quiet sessions: %w", err)
	}
	calls, err := listQuietCalls(ctx, querier, crypto, quiet)
	if err != nil {
		return nil, nil, err
	}
	for _, call := range calls {
		sessions = append(sessions, call.sessionID)
		messages = append(messages, call.messageID)
	}
	return sessions, messages, nil
}

func (r *OrchestrationRepo) ReadSleepingParticipation(ctx context.Context, threadID, handoffID int64) (domain.SleepingParticipation, error) {
	querier := QuerierFromContext(ctx, r.pool)
	var sessionID int64
	var isWokenForSeat bool
	err := querier.QueryRow(ctx, `
		SELECT h.session_id, tp.woken_for_seat
		FROM handoffs h
		JOIN thread_participants tp ON tp.session_id = h.session_id
		WHERE h.id = $2 AND tp.thread_id = $1 AND NOT tp.woken_by_all
	`, threadID, handoffID).Scan(&sessionID, &isWokenForSeat)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.SleepingParticipationOrdinary, nil
	}
	if err != nil {
		return "", fmt.Errorf("read participation of handoff %d in thread %d: %w", handoffID, threadID, err)
	}
	calls, err := listQuietCalls(ctx, querier, r.crypto, []int64{sessionID})
	if err != nil {
		return "", err
	}
	for _, call := range calls {
		if call.threadID != threadID {
			continue
		}
		if isWokenForSeat {
			return domain.SleepingParticipationOrdinary, nil
		}
		return domain.SleepingParticipationQuietCalled, nil
	}
	return domain.SleepingParticipationQuiet, nil
}

func noteLeftQuietSQL(receivedAt string) string {
	return `
		INSERT INTO thread_receipts (session_id, thread_id, received_upto, received_at, mode, left_quiet)
		SELECT gone.session_id, gone.thread_id, gone.reads_from, ` + receivedAt + `, 'push', NOT gone.woken_by_all
		FROM gone
		WHERE NOT gone.woken_by_all OR EXISTS (
			SELECT 1 FROM thread_receipts former
			WHERE former.session_id = gone.session_id AND former.thread_id = gone.thread_id AND former.left_quiet
		)
		ON CONFLICT (session_id, thread_id) DO UPDATE
		SET left_quiet = EXCLUDED.left_quiet,
		    received_upto = GREATEST(thread_receipts.received_upto, EXCLUDED.received_upto)`
}

func keepQuietParticipation(ctx context.Context, querier Querier, threadID, predecessorSessionID, successorSessionID int64) error {
	if _, err := querier.Exec(ctx, `
		UPDATE thread_participants successor
		SET woken_by_all = FALSE
		WHERE successor.thread_id = $1 AND successor.session_id = $3
		  AND NOT COALESCE(
		      (SELECT bool_or(predecessor.woken_by_all) FROM thread_participants predecessor
		       WHERE predecessor.thread_id = $1 AND predecessor.session_id = $2),
		      (SELECT NOT former.left_quiet FROM thread_receipts former
		       WHERE former.thread_id = $1 AND former.session_id = $2),
		      TRUE
		  )
	`, threadID, predecessorSessionID, successorSessionID); err != nil {
		return fmt.Errorf("keep quiet participation %d -> %d in thread %d: %w", predecessorSessionID, successorSessionID, threadID, err)
	}
	return nil
}

func rewindToHeldMessages(ctx context.Context, querier Querier, sessionID int64, now time.Time) error {
	var cursor, firstHeld int64
	err := querier.QueryRow(ctx, `
		SELECT s.inbox_msg_cursor, MIN(m.id)
		FROM sessions s
		JOIN thread_participants tp ON tp.session_id = s.id AND NOT tp.woken_by_all
		LEFT JOIN thread_receipts tr ON tr.session_id = s.id AND tr.thread_id = tp.thread_id
		JOIN messages m ON m.thread_id = tp.thread_id
		     AND m.id > GREATEST(tp.reads_from - 1, COALESCE(tr.received_upto, 0))
		WHERE s.id = $1
		  AND m.id <= s.inbox_msg_cursor
		  AND m.deleted_at IS NULL
		  AND m.archived_at IS NULL
		  AND NOT m.silent
		GROUP BY s.id
	`, sessionID).Scan(&cursor, &firstHeld)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("find messages held for session %d: %w", sessionID, err)
	}
	if _, err := querier.Exec(ctx, `
		INSERT INTO thread_receipts (session_id, thread_id, received_upto, received_at, mode)
		SELECT s.id, tp.thread_id, MAX(m.id), $3, 'push'
		FROM sessions s
		JOIN thread_participants tp ON tp.agent_id = s.agent_id
		     AND (tp.session_id IS NULL OR tp.session_id = s.id)
		     AND tp.woken_by_all
		JOIN messages m ON m.thread_id = tp.thread_id AND m.id <= `+messageLookbackSQL("$2::bigint")+`
		WHERE s.id = $1
		GROUP BY s.id, tp.thread_id
		ON CONFLICT (session_id, thread_id) DO NOTHING
	`, sessionID, cursor, now); err != nil {
		return fmt.Errorf("seed receipts before rewinding session %d: %w", sessionID, err)
	}
	if _, err := querier.Exec(ctx, `UPDATE sessions SET inbox_msg_cursor = $2 WHERE id = $1`, sessionID, firstHeld-1); err != nil {
		return fmt.Errorf("rewind session %d to its held messages: %w", sessionID, err)
	}
	return nil
}
