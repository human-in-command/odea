package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
	structuresports "odea/server/internal/ports/structures"
)

var _ structuresports.SeatWaitRepository = (*CrewRepo)(nil)

const keptBySeatWaitSQL = `EXISTS (
			SELECT 1 FROM seat_waits kept JOIN crews following ON following.id = kept.crew_id AND following.removed_at IS NULL
			WHERE kept.request_status_id = rs.id
		)`

func openSeatWaitSQL(extraJoin, extraCond string) string {
	return `EXISTS (
		       SELECT 1 FROM seat_waits wait
		       JOIN request_statuses rs ON rs.id = wait.request_status_id AND rs.left_at IS NULL` + extraJoin + `
		       JOIN messages m ON m.id = rs.message_id AND m.kind = 'request' AND m.deleted_at IS NULL AND m.withdrawn_at IS NULL
		       JOIN threads t ON t.id = m.thread_id AND t.state = 'open' AND t.archived_at IS NULL
		       WHERE wait.crew_id = c.id AND wait.seat_key IS NOT NULL AND ` + openRequestRowSQL("m", "rs") + extraCond + `)`
}

func (r *CrewRepo) ListFollowedCrews(ctx context.Context) ([]domain.FollowedCrew, error) {
	var crews []domain.FollowedCrew
	if err := eachRow(ctx, QuerierFromContext(ctx, r.pool), func(rows pgx.Rows) error {
		var crew domain.FollowedCrew
		err := rows.Scan(&crew.ID, &crew.Owner, &crew.IsRemoved)
		crews = append(crews, crew)
		return err
	}, `
		SELECT c.id, st.owner_user_id, c.removed_at IS NOT NULL
		FROM crews c JOIN structures st ON st.id = c.structure_id
		WHERE (c.removed_at IS NULL
		  AND (EXISTS (
		           SELECT 1 FROM seat_holds held
		           LEFT JOIN session_lineages lin ON lin.id = held.lineage_id
		           LEFT JOIN sessions s ON s.id = lin.current_session_id
		           WHERE held.crew_id = c.id AND held.ended_at IS NULL
		             AND (held.lineage_id IS NULL
		                  OR s.ended_at IS NULL
		                  OR EXISTS (
		                      SELECT 1 FROM handoffs h
		                      WHERE h.session_id = s.id
		                        AND (h.state IN ('hibernated', 'launch')
		                             OR (h.state = 'handoff_note' AND h.deposited_at IS NOT NULL))
		                  ))
		       )
		       OR (c.mode = 'block' AND (
		           c.paused_at IS NOT NULL
		           OR EXISTS (SELECT 1 FROM crew_seat_absences abs WHERE abs.crew_id = c.id AND NOT abs.pause_lifted)
		       ))
		       OR `+openSeatWaitSQL("", "")+`
		       OR EXISTS (SELECT 1 FROM crew_agreements asked WHERE asked.crew_id = c.id AND asked.state = 'pending' AND asked.approver_seat_key IS NOT NULL)))
		   OR (c.removed_at IS NOT NULL AND `+openSeatWaitSQL("\n\t\t       JOIN sessions hs ON hs.id = rs.session_id", " AND "+goneSessionSQL("hs"))+`)
		ORDER BY c.id
	`); err != nil {
		return nil, fmt.Errorf("list the crews whose requests are followed: %w", err)
	}
	return crews, nil
}

const crewOwnerSQL = `(SELECT owner_user_id FROM followed)`

func goneSessionSQL(session string) string {
	return session + `.ended_at IS NOT NULL AND NOT EXISTS (SELECT 1 FROM handoffs next
		WHERE next.session_id = ` + session + `.id AND next.state IN ('handoff_note', 'launch', 'hibernated'))`
}

func ownerPauseSQL(session, resumedAlso string) string {
	return waitingCardSQL(
		"card.author_session IN (SELECT mine.id FROM sessions mine WHERE mine.lineage_id = "+session+".lineage_id)",
		"(ca.agent_type = 'human' AND ca.user_id = "+crewOwnerSQL+") OR (cm.is_interface AND cm.owner_user_id = "+crewOwnerSQL+")") + `,
		GREATEST((SELECT max(card.answered_at) FROM messages card
		          JOIN sessions mine ON mine.id = card.author_session AND mine.lineage_id = ` + session + `.lineage_id
		          JOIN agents answering ON answering.id = card.answered_by AND answering.agent_type = 'human' AND answering.user_id = ` + crewOwnerSQL + `
		          WHERE card.kind = 'request'), ` + resumedAlso + `)`
}

var awaitedRequestsSQL = `
	WITH followed AS (
		SELECT st.owner_user_id FROM crews c JOIN structures st ON st.id = c.structure_id WHERE c.id = $1
	)
	SELECT rs.id, m.id, m.thread_id, m.created_at, rs.started_at, rs.eta_minutes,
	       COALESCE(CASE WHEN held.stops_since IS NOT NULL THEN held.counts_for_key END, wait.seat_key, held.seat_key, held.counts_for_key, ''),
	       COALESCE(wait.asked_at, GREATEST(m.created_at, held.started_at), m.created_at),
	       wait.reminded_at, COALESCE(wait.has_announced, FALSE) OR rs.eta_minutes IS NOT NULL, COALESCE(wait.is_at_requester, FALSE), COALESCE(wait.left_seats, '{}'),
	       held.stops_since IS NOT NULL, held.id IS NULL AND ` + goneSessionSQL("hs") + `,
	       EXISTS (
	           SELECT 1 FROM crew_threads linked
	           WHERE linked.thread_id = m.thread_id AND m.created_at < linked.linked_at
	             AND NOT (linked.crew_id <> $1 AND linked.left_plan_at IS NULL AND EXISTS (
	                 SELECT 1 FROM crew_thread_readers approved
	                 WHERE approved.thread_id = linked.thread_id AND approved.party = 'owner_agents'
	             ))
	       ),
	       COALESCE((
	           SELECT array_agg(approved.seat_key ORDER BY approved.seat_key)
	           FROM crew_threads linked
	           JOIN crew_thread_readers approved ON approved.thread_id = linked.thread_id AND approved.party = 'seat'
	           WHERE linked.thread_id = m.thread_id AND linked.crew_id = $1
	             AND ` + pastGuardedSQL("linked") + ` AND m.created_at < linked.linked_at
	       ), '{}'::text[]),
	       COALESCE((
	           SELECT array_agg(DISTINCT reader_hold.lineage_id ORDER BY reader_hold.lineage_id)
	           FROM crew_threads linked
	           JOIN seat_holds reader_hold ON reader_hold.crew_id = $1 AND reader_hold.ended_at IS NULL AND reader_hold.seat_key IS NOT NULL
	           JOIN session_lineages reader_line ON reader_line.id = reader_hold.lineage_id
	           JOIN sessions reader_session ON reader_session.id = reader_line.current_session_id
	           JOIN thread_participants present ON present.thread_id = m.thread_id AND present.agent_id = reader_session.agent_id
	                AND (present.session_id IS NULL OR present.session_id = reader_session.id) AND present.reads_from <= m.id
	           WHERE linked.thread_id = m.thread_id AND m.created_at < linked.linked_at
	       ), '{}'::bigint[]),
	       ` + gestureActorColumnsSQL("ha", "hs", "hm", "hu", "held") + `,
	       ` + ownerPauseSQL("hs", "NULL::timestamptz") + `,
	       ` + gestureActorColumnsSQL("qa", "qs", "qm", "qu", "asking") + `,
	       ` + ownerPauseSQL("qs", `(SELECT max(said.created_at) FROM messages said
	            JOIN sessions mine ON mine.id = said.author_session AND mine.lineage_id = qs.lineage_id
	            WHERE said.thread_id = m.thread_id AND said.kind <> 'system' AND said.deleted_at IS NULL)`) + `
	FROM request_statuses rs
	JOIN messages m ON m.id = rs.message_id AND m.kind = 'request' AND m.deleted_at IS NULL AND m.withdrawn_at IS NULL
	JOIN threads t ON t.id = m.thread_id AND t.state = 'open' AND t.archived_at IS NULL
	JOIN sessions hs ON hs.id = rs.session_id
	JOIN agents ha ON ha.id = hs.agent_id
	LEFT JOIN machines hm ON hm.id = ha.machine_id
	LEFT JOIN users hu ON hu.id = ha.user_id
	LEFT JOIN seat_holds held ON held.crew_id = $1 AND held.lineage_id = hs.lineage_id AND held.ended_at IS NULL
	     AND (held.seat_key IS NOT NULL OR held.stops_since IS NOT NULL)
	LEFT JOIN seat_waits wait ON wait.request_status_id = rs.id AND wait.crew_id = $1
	LEFT JOIN sessions qs ON qs.id = m.author_session
	LEFT JOIN agents qa ON qa.id = COALESCE(qs.agent_id, m.author_agent)
	LEFT JOIN machines qm ON qm.id = qa.machine_id
	LEFT JOIN users qu ON qu.id = qa.user_id
	LEFT JOIN seat_holds asking ON asking.crew_id = $1 AND asking.lineage_id = qs.lineage_id AND asking.ended_at IS NULL
	     AND asking.stops_since IS NULL
	WHERE EXISTS (SELECT 1 FROM followed) AND ` + openRequestRowSQL("m", "rs") + ` AND rs.left_at IS NULL
	  AND (wait.seat_key IS NOT NULL OR (wait.id IS NULL AND held.id IS NOT NULL AND NOT EXISTS (
	        SELECT 1 FROM seat_waits other JOIN crews following ON following.id = other.crew_id AND following.removed_at IS NULL
	        WHERE other.request_status_id = rs.id AND other.crew_id <> $1 AND other.seat_key IS NOT NULL)))
	ORDER BY m.id, rs.id`

func (r *CrewRepo) ListAwaitedRequests(ctx context.Context, crewID int64) ([]domain.AwaitedRequest, error) {
	var awaited []domain.AwaitedRequest
	if err := eachRow(ctx, QuerierFromContext(ctx, r.pool), func(rows pgx.Rows) error {
		request, err := scanAwaitedRequest(rows)
		awaited = append(awaited, request)
		return err
	}, awaitedRequestsSQL, crewID); err != nil {
		return nil, fmt.Errorf("list the requests that wait in crew %d: %w", crewID, err)
	}
	return awaited, nil
}

func scanAwaitedRequest(rows pgx.Rows) (domain.AwaitedRequest, error) {
	var request domain.AwaitedRequest
	var holder, requester gestureActorRow
	var seat string
	var left, approved []string
	var startedAt, remindedAt, holderResumed, requesterResumed *time.Time
	var announced *int
	columns := []any{
		&request.StatusID, &request.Request.MessageID, &request.Request.ThreadID, &request.Request.PostedAt, &startedAt, &announced,
		&seat, &request.Wait.AskedAt, &remindedAt, &request.Wait.HasAnnounced, &request.Wait.IsAtRequester, &left, &request.IsStopping, &request.IsHolderGone,
		&request.Past.IsBeforeLink, &approved, &request.Past.ReaderLineages,
	}
	columns = append(append(columns, holder.columns()...), &request.HolderPause.IsWaiting, &holderResumed)
	columns = append(append(columns, requester.columns()...), &request.RequesterPause.IsWaiting, &requesterResumed)
	if err := rows.Scan(columns...); err != nil {
		return request, err
	}
	request.Holder, request.Requester = holder.read(), requester.read()
	request.Wait.Seat, request.Wait.RemindedAt = domain.SeatKey(seat), derefTime(remindedAt)
	request.HolderPause.ResumedAt, request.RequesterPause.ResumedAt = derefTime(holderResumed), derefTime(requesterResumed)
	request.Wait.LeftSeats, request.Past.ApprovedSeats = seatKeys(left), seatKeys(approved)
	if startedAt != nil && announced != nil {
		request.Wait.AnnouncedUntil = startedAt.Add(time.Duration(*announced) * time.Minute)
	}
	return request, nil
}

func (r *CrewRepo) lockAwaitedRequest(ctx context.Context, request domain.AwaitedRequest) (bool, error) {
	var statusID int64
	err := QuerierFromContext(ctx, r.pool).QueryRow(ctx, `
		SELECT rs.id FROM request_statuses rs JOIN messages m ON m.id = rs.message_id
		WHERE rs.id = $1 AND rs.session_id = $2 AND `+openRequestRowSQL("m", "rs")+`
		FOR UPDATE OF rs
	`, request.StatusID, request.Holder.Session).Scan(&statusID)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("lock request status %d: %w", request.StatusID, err)
	}
	return true, nil
}

func (r *CrewRepo) RemindRequest(ctx context.Context, crewID int64, request domain.AwaitedRequest, now time.Time) (bool, error) {
	isWaiting := false
	err := withinTxIfNeeded(ctx, r.pool, func(txCtx context.Context) error {
		var err error
		if isWaiting, err = r.lockAwaitedRequest(txCtx, request); err != nil || !isWaiting {
			return err
		}
		wait := request.Wait
		wait.RemindedAt = now
		if err := r.saveRequestWait(txCtx, crewID, request.StatusID, wait); err != nil {
			return err
		}
		if err := r.markSeatWake(txCtx, request.StatusID, true); err != nil {
			return err
		}
		return r.TellRelay(txCtx, request.Holder.Session, request.ReminderLine(), now)
	})
	return isWaiting, err
}

func (r *CrewRepo) markSeatWake(ctx context.Context, statusID int64, wakes bool) error {
	if _, err := QuerierFromContext(ctx, r.pool).Exec(ctx, `UPDATE seat_waits SET wakes_holder = $2 WHERE request_status_id = $1`, statusID, wakes); err != nil {
		return fmt.Errorf("mark wake state of request status %d: %w", statusID, err)
	}
	return nil
}

func (r *CrewRepo) saveRequestWait(ctx context.Context, crewID, statusID int64, wait domain.SeatWait) error {
	if _, err := QuerierFromContext(ctx, r.pool).Exec(ctx, `
		INSERT INTO seat_waits (crew_id, request_status_id, seat_key, asked_at, reminded_at, has_announced, is_at_requester, left_seats)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		ON CONFLICT (request_status_id) WHERE request_status_id IS NOT NULL
		DO UPDATE SET crew_id = EXCLUDED.crew_id, seat_key = EXCLUDED.seat_key, asked_at = EXCLUDED.asked_at,
		              reminded_at = EXCLUDED.reminded_at, has_announced = EXCLUDED.has_announced,
		              is_at_requester = EXCLUDED.is_at_requester, left_seats = EXCLUDED.left_seats
	`, crewID, statusID, nonEmptyStringPtr(string(wait.Seat)), wait.AskedAt, timeOrNull(wait.RemindedAt), wait.HasAnnounced, wait.IsAtRequester, seatTexts(wait.LeftSeats)); err != nil {
		return fmt.Errorf("keep since when crew %d waits for request status %d: %w", crewID, statusID, err)
	}
	return nil
}

func (r *CrewRepo) ForgetRequests(ctx context.Context, crewID int64, statusIDs []int64) error {
	if len(statusIDs) == 0 {
		return nil
	}
	if _, err := QuerierFromContext(ctx, r.pool).Exec(ctx, `DELETE FROM seat_waits WHERE request_status_id = ANY($1::bigint[]) AND crew_id = $2`, statusIDs, crewID); err != nil {
		return fmt.Errorf("forget the waits of request statuses %v in crew %d: %w", statusIDs, crewID, err)
	}
	return nil
}
