package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
)

type linkedThread struct {
	approval          domain.ThreadApproval
	crewID            int64
	firstNewMessageID int64
}

func outsideStoppedAtSQL(threadIDColumn string) string {
	return `(
		SELECT linked.linked_at FROM crew_threads linked
		WHERE linked.thread_id = ` + threadIDColumn + ` AND linked.left_plan_at IS NULL AND NOT EXISTS (
			SELECT 1 FROM crew_thread_readers approved WHERE approved.thread_id = linked.thread_id AND approved.party = 'outside'
		)
	)`
}

func readLinkedThreads(ctx context.Context, querier Querier, threadIDs []int64, briefMessageID int64) (map[int64]linkedThread, error) {
	linked := map[int64]linkedThread{}
	if err := eachRow(ctx, querier, func(rows pgx.Rows) error {
		var threadID, crewID, firstNewMessageID int64
		var party, seat string
		if err := rows.Scan(&threadID, &crewID, &firstNewMessageID, &party, &seat); err != nil {
			return err
		}
		read := linked[threadID]
		read.approval.IsLinked, read.crewID, read.firstNewMessageID = true, crewID, firstNewMessageID
		if party != "" {
			read.approval.Readers = append(read.approval.Readers, domain.ThreadReader{Party: domain.PlanParty(party), Seat: domain.SeatKey(seat)})
		}
		linked[threadID] = read
		return nil
	}, `
		SELECT ct.thread_id, ct.crew_id, COALESCE((
			SELECT max(m.id) FROM messages m WHERE m.thread_id = ct.thread_id AND ($2::bigint = 0 OR m.id < $2)
		), 0) + 1, COALESCE(approved.party, ''), COALESCE(approved.seat_key, '')
		FROM crew_threads ct
		LEFT JOIN crew_thread_readers approved ON approved.thread_id = ct.thread_id
		WHERE ct.thread_id = ANY($1::bigint[]) AND ct.linked_at IS NOT NULL AND ct.left_plan_at IS NULL
	`, threadIDs, briefMessageID); err != nil {
		return nil, fmt.Errorf("read who may read the past of threads %v: %w", threadIDs, err)
	}
	return linked, nil
}

func launchedReadsFrom(ctx context.Context, querier Querier, threadID, sessionID, briefMessageID int64) (int64, error) {
	linked, err := readLinkedThreads(ctx, querier, []int64{threadID}, briefMessageID)
	if err != nil {
		return 0, err
	}
	thread, isLinked := linked[threadID]
	if !isLinked {
		return 0, nil
	}
	reader := domain.ThreadReader{Party: domain.PlanPartyOwnerAgents}
	var seat string
	err = querier.QueryRow(ctx, `
		SELECT h.seat_key FROM sessions s
		JOIN session_lineages l ON l.id = s.lineage_id AND l.current_session_id = s.id
		JOIN seat_holds h ON h.lineage_id = l.id
		WHERE s.id = $1 AND h.crew_id = $2 AND h.seat_key IS NOT NULL AND h.ended_at IS NULL
		LIMIT 1
	`, sessionID, thread.crewID).Scan(&seat)
	switch {
	case err == nil:
		reader = domain.ThreadReader{Party: domain.PlanPartySeat, Seat: domain.SeatKey(seat)}
	case !errors.Is(err, pgx.ErrNoRows):
		return 0, fmt.Errorf("read the seat of session %d in crew %d: %w", sessionID, thread.crewID, err)
	}
	return thread.approval.ReadsFrom(reader, thread.firstNewMessageID), nil
}

func openPastToApprovedSeats(ctx context.Context, querier Querier, whereSQL string, scopeID int64) error {
	if _, err := querier.Exec(ctx, `
		UPDATE thread_participants tp SET reads_from = 0
		FROM crew_threads ct
		JOIN crew_thread_readers approved ON approved.thread_id = ct.thread_id AND approved.party = 'seat'
		JOIN seat_holds h ON h.crew_id = ct.crew_id AND h.seat_key = approved.seat_key AND h.ended_at IS NULL
		JOIN session_lineages l ON l.id = h.lineage_id
		WHERE tp.thread_id = ct.thread_id AND tp.session_id = l.current_session_id AND tp.reads_from > 0
		  AND ct.linked_at IS NOT NULL AND ct.left_plan_at IS NULL AND `+whereSQL,
		scopeID); err != nil {
		return fmt.Errorf("open the past of linked threads to their seats: %w", err)
	}
	return nil
}
