package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
)

func (r *OrchestrationRepo) EnterSeatThreads(ctx context.Context, sessionID int64, now time.Time) error {
	return withinTxIfNeeded(ctx, r.pool, func(txCtx context.Context) error {
		return enterSeatThreads(txCtx, QuerierFromContext(txCtx, r.pool), r.crypto, sessionID, now)
	})
}

func enterSeatThreads(ctx context.Context, querier Querier, crypto contentCrypto, sessionID int64, now time.Time) error {
	var crewID, ownerUserID int64
	var seat string
	err := querier.QueryRow(ctx, `
		SELECT h.crew_id, st.owner_user_id, h.seat_key
		FROM sessions s
		JOIN session_lineages l ON l.id = s.lineage_id AND l.current_session_id = s.id
		JOIN seat_holds h ON h.lineage_id = l.id AND h.seat_key IS NOT NULL AND h.ended_at IS NULL
		JOIN crews c ON c.id = h.crew_id AND c.removed_at IS NULL
		JOIN structures st ON st.id = c.structure_id
		WHERE s.id = $1 AND s.ended_at IS NULL
	`, sessionID).Scan(&crewID, &ownerUserID, &seat)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read the seat that session %d takes: %w", sessionID, err)
	}
	plan, found, err := readCrewPlan(ctx, querier, crypto, ownerUserID, crewID)
	if err != nil || !found {
		return err
	}
	threadIDs := []int64{}
	if err := eachRow(ctx, querier, func(rows pgx.Rows) error {
		var threadID int64
		if err := rows.Scan(&threadID); err != nil {
			return err
		}
		threadIDs = append(threadIDs, threadID)
		return nil
	}, `
		SELECT thread_id FROM crew_threads
		WHERE crew_id = $1 AND plan_object = 'thread' AND left_plan_at IS NULL AND plan_key = ANY($2::text[])
		ORDER BY thread_id
	`, crewID, textKeys(plan.ThreadsPresentToSeat(domain.SeatKey(seat)))); err != nil {
		return fmt.Errorf("list the threads of seat %s of crew %d: %w", seat, crewID, err)
	}
	if err := enterStandingThreads(ctx, querier, crypto, sessionID, threadIDs, now); err != nil {
		return err
	}
	if _, err := querier.Exec(ctx, `
		UPDATE thread_participants tp SET woken_by_all = ct.plan_key <> ALL($3::text[])
		FROM crew_threads ct
		WHERE ct.crew_id = $1 AND ct.plan_object = 'thread' AND ct.left_plan_at IS NULL
		  AND tp.thread_id = ct.thread_id AND tp.session_id = $2
		  AND tp.woken_by_all <> (ct.plan_key <> ALL($3::text[]))
	`, crewID, sessionID, textKeys(plan.ThreadsQuietToSeat(domain.SeatKey(seat)))); err != nil {
		return fmt.Errorf("settle what wakes session %d in the threads of crew %d: %w", sessionID, crewID, err)
	}
	return nil
}

func settlePlanWake(ctx context.Context, querier Querier, threadID int64, rule domain.PlanWakeRule) error {
	if len(rule.Sessions) == 0 {
		return nil
	}
	if _, err := querier.Exec(ctx, `
		UPDATE thread_participants SET woken_by_all = session_id <> ALL(COALESCE($3::bigint[], '{}'))
		WHERE thread_id = $1 AND session_id = ANY($2::bigint[])
		  AND woken_by_all <> (session_id <> ALL(COALESCE($3::bigint[], '{}')))
	`, threadID, rule.Sessions, rule.Quiet); err != nil {
		return fmt.Errorf("settle what wakes the seats in thread %d: %w", threadID, err)
	}
	return nil
}

func enterStandingThreads(ctx context.Context, querier Querier, crypto contentCrypto, sessionID int64, threadIDs []int64, now time.Time) error {
	if len(threadIDs) == 0 {
		return nil
	}
	owners := map[int64]*int64{}
	var entered []int64
	var session string
	if err := eachRow(ctx, querier, func(rows pgx.Rows) error {
		var threadID int64
		var ownerUserID *int64
		if err := rows.Scan(&threadID, &ownerUserID, &session); err != nil {
			return err
		}
		entered, owners[threadID] = append(entered, threadID), ownerUserID
		return nil
	}, `
		WITH entrant AS (
			SELECT s.id, s.agent_id, a.name || '@' || m.name || '#' || s.code AS address
			FROM sessions s JOIN agents a ON a.id = s.agent_id JOIN machines m ON m.id = a.machine_id
			WHERE s.id = $1 AND s.ended_at IS NULL
		), entered AS (
			INSERT INTO thread_participants (thread_id, agent_id, session_id, role, joined_at, added_by, reads_from)
			SELECT t.id, entrant.agent_id, entrant.id, 'member', $3::timestamptz, NULL, 0
			FROM threads t CROSS JOIN entrant
			WHERE t.id = ANY($2::bigint[]) AND t.state = 'open'
			ON CONFLICT (thread_id, agent_id, COALESCE(session_id, 0)) DO NOTHING
			RETURNING thread_id
		)
		SELECT entered.thread_id, t.owner_user_id, entrant.address
		FROM entered JOIN threads t ON t.id = entered.thread_id CROSS JOIN entrant
		ORDER BY entered.thread_id
	`, sessionID, threadIDs, now); err != nil {
		return fmt.Errorf("enter session %d in its standing threads: %w", sessionID, err)
	}
	for _, threadID := range entered {
		if err := seedStandingThreadReceipt(ctx, querier, sessionID, threadID, now); err != nil {
			return err
		}
		event, eventData, err := domain.EncodeEventFields(domain.JoinedEvent{
			Actor: domain.SystemEventActor(), Cause: domain.JoinCauseLaunch, Participant: session, SessionID: sessionID,
		})
		if err != nil {
			return fmt.Errorf("encode the entry of session %d in thread %d: %w", sessionID, threadID, err)
		}
		if _, err := insertLaunchSystemMessage(ctx, querier, crypto, threadID, owners[threadID], nil, "joined: "+session, &event, event, eventData, now); err != nil {
			return err
		}
	}
	return nil
}

func seedStandingThreadReceipt(ctx context.Context, querier Querier, sessionID, threadID int64, now time.Time) error {
	var received *int64
	if err := querier.QueryRow(ctx, `
		SELECT max(seen.received_upto)
		FROM sessions s
		JOIN sessions relay ON relay.lineage_id = s.lineage_id AND relay.id <> s.id
		JOIN thread_receipts seen ON seen.session_id = relay.id AND seen.thread_id = $2
		WHERE s.id = $1
	`, sessionID, threadID).Scan(&received); err != nil {
		return fmt.Errorf("read what the relays of session %d received in thread %d: %w", sessionID, threadID, err)
	}
	if received == nil {
		if err := seedSessionThreadReceiptFromCommittedMax(ctx, querier, sessionID, threadID, now); err != nil {
			return fmt.Errorf("seed the receipt of session %d in thread %d: %w", sessionID, threadID, err)
		}
		return nil
	}
	if _, err := querier.Exec(ctx, `
		INSERT INTO thread_receipts (session_id, thread_id, received_upto, received_at, mode)
		VALUES ($1, $2, $3, $4, 'push')
	`+upsertThreadReceiptConflictSQL, sessionID, threadID, *received, now); err != nil {
		return fmt.Errorf("seed the receipt of session %d in thread %d: %w", sessionID, threadID, err)
	}
	return nil
}
