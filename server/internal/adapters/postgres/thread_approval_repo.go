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

func pastGuardedSQL(linked string) string {
	return `(` + linked + `.left_plan_at IS NULL OR EXISTS (
		SELECT 1 FROM crews guarding WHERE guarding.id = ` + linked + `.crew_id AND guarding.removed_at IS NULL
	))`
}

func outsideStoppedAtSQL(threadIDColumn string) string {
	return `(
		SELECT linked.linked_at FROM crew_threads linked
		WHERE linked.thread_id = ` + threadIDColumn + ` AND ` + pastGuardedSQL("linked") + ` AND NOT EXISTS (
			SELECT 1 FROM crew_thread_readers approved WHERE approved.thread_id = linked.thread_id AND approved.party = 'outside'
		)
	)`
}

var stoppedByLinkSQL = `(` + outsideAgentSQL("a", "m", "t.owner_user_id") + ` AND COALESCE(pi.created_at < ` + outsideStoppedAtSQL("t.id") + `, FALSE))`

func thereBeforeLinkSQL(participant string) string {
	return `EXISTS (
		SELECT 1 FROM crew_threads linked
		WHERE linked.thread_id = ` + participant + `.thread_id AND linked.linked_at IS NOT NULL AND (
			` + participant + `.joined_at < linked.linked_at
			OR EXISTS (
				SELECT 1 FROM sessions mine
				JOIN sessions relay ON relay.lineage_id = mine.lineage_id
				JOIN messages said ON said.author_session = relay.id AND said.thread_id = linked.thread_id
				WHERE mine.id = ` + participant + `.session_id AND said.created_at < linked.linked_at
			)
		)
	)`
}

var invitedBeforeLinkSQL = `EXISTS (
			SELECT 1 FROM crew_threads linked
			WHERE linked.thread_id = t.id AND pi.created_at < linked.linked_at AND ` + pastGuardedSQL("linked") + `
			  AND NOT EXISTS (
				SELECT 1 FROM crew_thread_readers approved
				WHERE approved.thread_id = linked.thread_id
				  AND approved.party = CASE WHEN ` + outsideAgentSQL("a", "m", "t.owner_user_id") + ` THEN 'outside' ELSE 'owner_agents' END
			  )
		)`

var invitedReadsFromSQL = `CASE WHEN ` + invitedBeforeLinkSQL + `
		THEN GREATEST(pi.reads_from, COALESCE((SELECT max(said.id) FROM messages said WHERE said.thread_id = t.id), 0) + 1) ELSE pi.reads_from END`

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
		WHERE ct.thread_id = ANY($1::bigint[]) AND ct.linked_at IS NOT NULL AND `+pastGuardedSQL("ct")+`
	`, threadIDs, briefMessageID); err != nil {
		return nil, fmt.Errorf("read who may read the past of threads %v: %w", threadIDs, err)
	}
	return linked, nil
}

var leftLinkedThreadUnapprovedSQL = unapprovedInLinkedThreadSQL("$1", "t.id", " AND "+pastGuardedSQL("linked"))

func unapprovedInLinkedThreadSQL(session, thread, whileLinkedSQL string) string {
	return `EXISTS (
	SELECT 1 FROM crew_threads linked
	LEFT JOIN LATERAL (
		SELECT held.seat_key FROM seat_holds held JOIN sessions gone ON gone.lineage_id = held.lineage_id
		WHERE gone.id = ` + session + ` AND held.crew_id = linked.crew_id AND held.seat_key IS NOT NULL AND held.ended_at IS NULL
		LIMIT 1
	) mine ON TRUE
	WHERE linked.thread_id = ` + thread + ` AND linked.linked_at IS NOT NULL` + whileLinkedSQL + ` AND NOT EXISTS (
		SELECT 1 FROM crew_thread_readers approved
		WHERE approved.thread_id = linked.thread_id
		  AND approved.party = CASE WHEN mine.seat_key IS NULL THEN 'owner_agents' ELSE 'seat' END
		  AND approved.seat_key = COALESCE(mine.seat_key, '')
	)
)`
}

func askedBeforeLinkSQL(message string) string {
	return `EXISTS (
		SELECT 1 FROM crew_threads linked
		WHERE linked.thread_id = ` + message + `.thread_id AND ` + message + `.created_at < linked.linked_at
	)`
}

func pastRequestClosedSQL(message, reader string) string {
	return `(` + askedBeforeLinkSQL(message) + `
		AND ` + unapprovedInLinkedThreadSQL(reader+".id", message+".thread_id", "") + `
		AND NOT EXISTS (
			SELECT 1 FROM thread_participants present
			WHERE present.thread_id = ` + message + `.thread_id AND present.agent_id = ` + reader + `.agent_id
			  AND (present.session_id IS NULL OR present.session_id = ` + reader + `.id) AND present.reads_from <= ` + message + `.id
		))`
}

func enteredAtSQL(at, thread string) string {
	return `GREATEST(` + at + `::timestamptz, (SELECT linked.linked_at FROM crew_threads linked WHERE linked.thread_id = ` + thread + `))`
}

func holdThreads[Scope int64 | []int64](ctx context.Context, querier Querier, whereSQL string, scope Scope) error {
	if _, err := querier.Exec(ctx, `SELECT id FROM threads WHERE `+whereSQL+` ORDER BY id FOR KEY SHARE`, scope); err != nil {
		return fmt.Errorf("hold the threads somebody enters: %w", err)
	}
	return nil
}

func launchedReadsFrom(ctx context.Context, querier Querier, threadID, sessionID, briefMessageID int64) (int64, error) {
	if err := holdThreads(ctx, querier, `id = $1`, threadID); err != nil {
		return 0, err
	}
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
