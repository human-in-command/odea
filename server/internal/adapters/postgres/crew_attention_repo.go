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

func (r *CrewRepo) ReadAttentionFacts(ctx context.Context, ownerUserID, crewID int64, since time.Time) (domain.AttentionFacts, error) {
	var facts domain.AttentionFacts
	querier := QuerierFromContext(ctx, r.pool)
	for _, read := range []func() error{
		func() error { return readAttentionHolds(ctx, querier, crewID, &facts) },
		func() error { return readAttentionRequests(ctx, querier, crewID, &facts) },
		func() error { return readAttentionObservations(ctx, querier, crewID, since, &facts) },
		func() error { return readAttentionThreads(ctx, querier, ownerUserID, crewID, &facts) },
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
		var seat string
		if err := rows.Scan(&seat, &hold.EndedAt); err != nil {
			return err
		}
		hold.Seat = domain.SeatKey(seat)
		facts.Holds = append(facts.Holds, hold)
		return nil
	}, `
		SELECT seat_key, ended_at FROM seat_holds
		WHERE crew_id = $1 AND seat_key IS NOT NULL
		ORDER BY id
	`, crewID)
}

func readAttentionRequests(ctx context.Context, querier Querier, crewID int64, facts *domain.AttentionFacts) error {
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
		SELECT m.id, m.thread_id, held.seat_key, m.created_at, rs.started_at, rs.eta_minutes,
		       EXISTS (
		           SELECT 1
		           FROM sessions mine
		           JOIN messages asked ON asked.author_session = mine.id
		           JOIN request_statuses waiting ON waiting.message_id = asked.id
		           JOIN agents human ON human.id = waiting.agent_id AND human.agent_type = 'human'
		           WHERE mine.lineage_id = s.lineage_id
		             AND waiting.done_at IS NULL AND waiting.closed_at IS NULL AND waiting.left_at IS NULL
		       )
		FROM request_statuses rs
		JOIN sessions s ON s.id = rs.session_id
		JOIN messages m ON m.id = rs.message_id AND m.kind = 'request'
		JOIN threads t ON t.id = m.thread_id AND t.state = 'open'
		JOIN LATERAL (
			SELECT h.seat_key FROM seat_holds h
			WHERE h.crew_id = $1 AND h.lineage_id = s.lineage_id AND h.seat_key IS NOT NULL
			ORDER BY h.id DESC
			LIMIT 1
		) held ON TRUE
		WHERE rs.done_at IS NULL AND rs.closed_at IS NULL AND rs.left_at IS NULL
		ORDER BY m.id
	`, crewID)
}

func readAttentionObservations(ctx context.Context, querier Querier, crewID int64, since time.Time, facts *domain.AttentionFacts) error {
	return eachRow(ctx, querier, func(rows pgx.Rows) error {
		var observation domain.StructureObservation
		var gesture, verdict, seatConstraint, threadConstraint, author string
		if err := rows.Scan(&observation.Version, &gesture, &verdict, &seatConstraint, &threadConstraint, &author,
			&observation.At); err != nil {
			return err
		}
		observation.Gesture, observation.Verdict = domain.StructureGestureKind(gesture), domain.StructureVerdict(verdict)
		observation.Ground = domain.StructureGround{Seat: domain.SeatConstraint(seatConstraint), Thread: domain.PlanThreadConstraint(threadConstraint)}
		observation.AuthorSeat = domain.SeatKey(author)
		facts.Observations = append(facts.Observations, observation)
		return nil
	}, `
		SELECT version_number, gesture, verdict, COALESCE(seat_constraint, ''), COALESCE(thread_constraint, ''),
		       COALESCE(author_seat_key, ''), created_at
		FROM structure_observations
		WHERE crew_id = $1 AND created_at >= $2
		ORDER BY id
	`, crewID, since)
}

func readAttentionThreads(ctx context.Context, querier Querier, ownerUserID, crewID int64, facts *domain.AttentionFacts) error {
	return eachRow(ctx, querier, func(rows pgx.Rows) error {
		var threadID int64
		var key, party, seat string
		var listener domain.AttentionListener
		if err := rows.Scan(&threadID, &key, &party, &seat, &listener.At); err != nil {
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
		       COALESCE(held.seat_key, ''), p.joined_at
		FROM crew_threads ct
		JOIN threads t ON t.id = ct.thread_id AND t.state = 'open'
		JOIN thread_participants p ON p.thread_id = ct.thread_id
		JOIN agents a ON a.id = p.agent_id
		LEFT JOIN machines m ON m.id = a.machine_id
		LEFT JOIN sessions s ON s.id = p.session_id
		LEFT JOIN seat_holds held ON held.crew_id = $1 AND held.lineage_id = s.lineage_id AND held.ended_at IS NULL
		     AND held.seat_key IS NOT NULL
		WHERE ct.crew_id = $1 AND ct.plan_object = 'thread' AND ct.left_plan_at IS NULL
		  AND (a.agent_type IN ('human', 'guest') OR (p.session_id IS NOT NULL AND s.ended_at IS NULL))
		ORDER BY ct.thread_id, p.joined_at, p.id
	`, crewID, ownerUserID)
}
