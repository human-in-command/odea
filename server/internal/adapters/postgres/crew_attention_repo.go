package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
	structuresports "odea/server/internal/ports/structures"
)

var _ structuresports.AttentionRepository = (*CrewRepo)(nil)

func (r *CrewRepo) ReadAttentionFacts(ctx context.Context, ownerUserID, crewID int64, now time.Time) (domain.AttentionFacts, error) {
	var facts domain.AttentionFacts
	querier := QuerierFromContext(ctx, r.pool)
	for _, read := range []func() error{
		func() error { return readAttentionHolds(ctx, querier, crewID, &facts) },
		func() error { return readAttentionRequests(ctx, querier, ownerUserID, crewID, &facts) },
		func() error { return readLeftRequests(ctx, querier, crewID, &facts) },
		func() error {
			return readAttentionObservations(ctx, querier, crewID, domain.AttentionLooksBackTo(now), &facts)
		},
		func() error { return readAttentionThreads(ctx, querier, ownerUserID, crewID, now, &facts) },
		func() error { return readAttentionWaitingHandoffs(ctx, querier, crewID, &facts) },
	} {
		if err := read(); err != nil {
			return facts, fmt.Errorf("read what needs attention in crew %d: %w", crewID, err)
		}
	}
	return facts, nil
}

func readAttentionHolds(ctx context.Context, querier Querier, crewID int64, facts *domain.AttentionFacts) error {
	return eachRow(ctx, querier, func(rows pgx.Rows) error {
		var hold domain.SeatHold
		var seat, countsFor, endReason string
		if err := rows.Scan(&seat, &countsFor, &hold.EndedAt, &endReason); err != nil {
			return err
		}
		hold.Seat, hold.CountsFor, hold.End = domain.SeatKey(seat), domain.SeatKey(countsFor), domain.SeatHoldEnd(endReason)
		facts.Holds = append(facts.Holds, hold)
		return nil
	}, `
		SELECT COALESCE(seat_key, ''), COALESCE(counts_for_key, ''), ended_at, COALESCE(end_reason, '') FROM seat_holds
		WHERE crew_id = $1 AND (ended_at IS NOT NULL OR stops_since IS NULL)
		ORDER BY id
	`, crewID)
}

func readAttentionRequests(ctx context.Context, querier Querier, ownerUserID, crewID int64, facts *domain.AttentionFacts) error {
	return eachRow(ctx, querier, func(rows pgx.Rows) error {
		var request domain.AttentionRequest
		var seat string
		if err := rows.Scan(&request.MessageID, &request.ThreadID, &seat, &request.At, &request.StartedAt, &request.ETAMinutes,
			&request.WaitsOwner); err != nil {
			return err
		}
		request.Seat = domain.SeatKey(seat)
		facts.Requests = append(facts.Requests, request)
		return nil
	}, `
		SELECT m.id, m.thread_id, held.seat_key, COALESCE(wait.asked_at, m.created_at), rs.started_at, rs.eta_minutes,
		       `+waitingCardSQL(
		"card.author_session IN (SELECT mine.id FROM sessions mine WHERE mine.lineage_id = s.lineage_id)",
		"(ca.agent_type = 'human' AND ca.user_id = $2) OR (cm.is_interface AND cm.owner_user_id = $2)")+`
		FROM request_statuses rs
		JOIN sessions s ON s.id = rs.session_id
		JOIN messages m ON m.id = rs.message_id AND m.kind = 'request' AND m.deleted_at IS NULL AND m.withdrawn_at IS NULL
		JOIN threads t ON t.id = m.thread_id AND t.state = 'open' AND t.archived_at IS NULL
		JOIN seat_holds held ON held.crew_id = $1 AND held.lineage_id = s.lineage_id AND held.ended_at IS NULL
		     AND held.seat_key IS NOT NULL
		LEFT JOIN seat_waits wait ON wait.request_status_id = rs.id AND wait.crew_id = $1 AND wait.seat_key = held.seat_key
		WHERE `+openRequestRowSQL("m", "rs")+` AND rs.left_at IS NULL
		ORDER BY m.id
	`, crewID, ownerUserID)
}

func readLeftRequests(ctx context.Context, querier Querier, crewID int64, facts *domain.AttentionFacts) error {
	return eachRow(ctx, querier, func(rows pgx.Rows) error {
		var request domain.AttentionRequest
		var seat string
		err := rows.Scan(&request.MessageID, &request.ThreadID, &seat, &request.At)
		request.Seat = domain.SeatKey(seat)
		facts.LeftRequests = append(facts.LeftRequests, request)
		return err
	}, `
		SELECT m.id, m.thread_id, wait.seat_key, m.created_at
		FROM seat_waits wait
		JOIN request_statuses rs ON rs.id = wait.request_status_id
		JOIN sessions s ON s.id = rs.session_id
		JOIN messages m ON m.id = rs.message_id AND m.kind = 'request' AND m.deleted_at IS NULL AND m.withdrawn_at IS NULL
		JOIN threads t ON t.id = m.thread_id AND t.state = 'open' AND t.archived_at IS NULL
		WHERE wait.crew_id = $1 AND wait.seat_key IS NOT NULL AND `+openRequestRowSQL("m", "rs")+` AND rs.left_at IS NULL
		  AND `+goneSessionSQL("s")+`
		  AND NOT EXISTS (SELECT 1 FROM seat_holds held WHERE held.crew_id = $1 AND held.lineage_id = s.lineage_id AND held.ended_at IS NULL)
		ORDER BY m.id
	`, crewID)
}

func readAttentionObservations(ctx context.Context, querier Querier, crewID int64, since time.Time, facts *domain.AttentionFacts) error {
	return eachRow(ctx, querier, func(rows pgx.Rows) error {
		var observation domain.StructureObservation
		var gesture, verdict, seatConstraint, threadConstraint, author string
		if err := rows.Scan(&observation.StructureID, &observation.Version, &gesture, &verdict, &seatConstraint, &threadConstraint, &author,
			&observation.At); err != nil {
			return err
		}
		observation.Gesture, observation.Verdict = domain.StructureGestureKind(gesture), domain.StructureVerdict(verdict)
		observation.Ground = domain.StructureGround{Seat: domain.SeatConstraint(seatConstraint), Thread: domain.PlanThreadConstraint(threadConstraint)}
		observation.AuthorSeat = domain.SeatKey(author)
		facts.Observations = append(facts.Observations, observation)
		return nil
	}, `
		SELECT structure_id, version_number, gesture, verdict, COALESCE(seat_constraint, ''), COALESCE(thread_constraint, ''),
		       COALESCE(author_seat_key, ''), created_at
		FROM structure_observations
		WHERE crew_id = $1 AND created_at >= $2 AND NOT is_from_move
		ORDER BY id
	`, crewID, since)
}

func readAttentionThreads(ctx context.Context, querier Querier, ownerUserID, crewID int64, now time.Time, facts *domain.AttentionFacts) error {
	return eachRow(ctx, querier, func(rows pgx.Rows) error {
		var threadID int64
		var key, party, seat string
		var listener domain.AttentionListener
		if err := rows.Scan(&threadID, &key, &party, &seat, &listener.At, &listener.WasThereBefore); err != nil {
			return err
		}
		listener.Party, listener.Seat = domain.PlanParty(party), domain.SeatKey(seat)
		last := len(facts.Threads) - 1
		if last < 0 || facts.Threads[last].ID != threadID {
			facts.Threads = append(facts.Threads, domain.AttentionThread{ID: threadID, Key: domain.PlanThreadKey(key)})
			last++
		}
		facts.Threads[last].Listeners = append(facts.Threads[last].Listeners, listener)
		return nil
	}, `
		SELECT ct.thread_id, ct.plan_key,
		       CASE
		           WHEN a.agent_type = 'human' AND a.user_id = $2 THEN 'owner'
		           WHEN a.agent_type IN ('human', 'guest') OR COALESCE(m.owner_user_id, a.user_id) IS DISTINCT FROM $2 THEN 'outside'
		           WHEN held.seat_key IS NOT NULL THEN 'seat'
		           ELSE 'owner_agents'
		       END,
		       COALESCE(held.seat_key, ''), p.joined_at, `+thereBeforeLinkSQL("p")+`
		FROM crew_threads ct
		JOIN threads t ON t.id = ct.thread_id AND t.state = 'open'
		JOIN thread_participants p ON p.thread_id = ct.thread_id
		JOIN agents a ON a.id = p.agent_id
		LEFT JOIN machines m ON m.id = a.machine_id
		LEFT JOIN sessions s ON s.id = p.session_id
		LEFT JOIN seat_holds held ON held.crew_id = $1 AND held.lineage_id = s.lineage_id AND held.ended_at IS NULL
		     AND held.seat_key IS NOT NULL
		WHERE ct.crew_id = $1 AND ct.plan_object = 'thread' AND ct.left_plan_at IS NULL
		  AND NOT EXISTS (SELECT 1 FROM seat_holds leaving WHERE leaving.crew_id = $1 AND leaving.lineage_id = s.lineage_id
		                  AND leaving.ended_at IS NULL AND leaving.stops_since IS NOT NULL)
		  AND (a.agent_type = 'human' OR (p.session_id IS NOT NULL AND s.ended_at IS NULL)
		       OR (a.agent_type = 'guest' AND EXISTS (
		           SELECT 1 FROM gateways g WHERE g.thread_id = p.thread_id AND g.agent_id = p.agent_id AND g.revoked_at IS NULL AND g.expires_at > $3)))
		ORDER BY ct.thread_id, p.joined_at, p.id
	`, crewID, ownerUserID, now)
}

func readAttentionWaitingHandoffs(ctx context.Context, querier Querier, crewID int64, facts *domain.AttentionFacts) error {
	return eachRow(ctx, querier, func(rows pgx.Rows) error {
		var handoff domain.AttentionHandoff
		var seat, cause string
		if err := rows.Scan(&handoff.HandoffID, &seat, &handoff.Since, &cause, &handoff.ThreadID); err != nil {
			return err
		}
		handoff.Seat = domain.SeatKey(seat)
		handoff.Cause = domain.HandoffWaitCause(cause)
		facts.Handoffs = append(facts.Handoffs, handoff)
		return nil
	}, `
		SELECT h.id, held.seat_key, COALESCE(h.waiting_since, h.deposited_at, h.requested_at),
		       COALESCE(h.wait_cause, 'no_model'),
		       COALESCE((
		           SELECT tp.thread_id
		           FROM thread_participants tp
		           JOIN threads t ON t.id = tp.thread_id
		           WHERE tp.session_id = h.session_id AND t.state = 'open' AND t.archived_at IS NULL
		           ORDER BY t.last_activity_at DESC, t.id DESC
		           LIMIT 1
		       ), 0)
		FROM handoffs h
		JOIN sessions s ON s.id = h.session_id
		JOIN seat_holds held ON held.crew_id = $1 AND held.lineage_id = s.lineage_id AND held.ended_at IS NULL
		     AND held.seat_key IS NOT NULL
		WHERE h.state = 'handoff_note'
		  AND (h.wait_cause IS NOT NULL OR h.waiting_since IS NOT NULL)
		ORDER BY h.id
	`, crewID)
}
