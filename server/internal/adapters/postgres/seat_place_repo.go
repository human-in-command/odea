package postgres

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
	structuresports "odea/server/internal/ports/structures"
)

var _ structuresports.SeatPlaceRepository = (*CrewRepo)(nil)

func (r *CrewRepo) ListSeatPlaces(ctx context.Context, crewID int64) ([]domain.SeatPlace, error) {
	loads, err := r.listSeatPlaces(ctx, crewID, `0`)
	places := make([]domain.SeatPlace, 0, len(loads))
	for _, load := range loads {
		places = append(places, load.SeatPlace)
	}
	return places, err
}

func (r *CrewRepo) ListSeatPlaceLoads(ctx context.Context, crewID int64) ([]domain.SeatPlaceLoad, error) {
	return r.listSeatPlaces(ctx, crewID, `(
		SELECT count(*) FROM request_statuses rs JOIN messages asked ON asked.id = rs.message_id JOIN threads t ON t.id = asked.thread_id
		WHERE rs.session_id = relay.id AND asked.kind = 'request' AND asked.deleted_at IS NULL AND asked.withdrawn_at IS NULL
		  AND t.state = 'open' AND `+openRequestRowSQL("asked", "rs")+`)::int`)
}

func (r *CrewRepo) listSeatPlaces(ctx context.Context, crewID int64, openRequestsSQL string) ([]domain.SeatPlaceLoad, error) {
	var places []domain.SeatPlaceLoad
	if err := eachRow(ctx, QuerierFromContext(ctx, r.pool), func(rows pgx.Rows) error {
		var place domain.SeatPlaceLoad
		var seat string
		if err := rows.Scan(&place.HoldID, &seat, &place.SessionID, &place.Lineage, &place.IsAwake, &place.OpenRequests); err != nil {
			return err
		}
		place.Seat = domain.SeatKey(seat)
		places = append(places, place)
		return nil
	}, `
		SELECT h.id, h.seat_key, COALESCE(relay.id, 0), COALESCE(h.lineage_id, 0), relay.id IS NOT NULL AND relay.ended_at IS NULL, `+openRequestsSQL+`
		FROM seat_holds h
		LEFT JOIN session_lineages l ON l.id = h.lineage_id
		LEFT JOIN sessions relay ON relay.id = l.current_session_id
		WHERE h.crew_id = $1 AND h.seat_key IS NOT NULL AND h.ended_at IS NULL AND h.stops_since IS NULL
		ORDER BY h.started_at, h.id
	`, crewID); err != nil {
		return nil, fmt.Errorf("list the places of crew %d: %w", crewID, err)
	}
	return places, nil
}

func (r *CrewRepo) StopSeat(ctx context.Context, crewID int64, seat, countsFor domain.SeatKey, now time.Time) error {
	querier := QuerierFromContext(ctx, r.pool)
	if _, err := querier.Exec(ctx, `
		UPDATE seat_holds
		SET stops_since = $4, seat_key = CASE WHEN $3::text IS NULL THEN seat_key END, counts_for_key = $3::text
		WHERE crew_id = $1 AND seat_key = $2 AND ended_at IS NULL
	`, crewID, string(seat), nonEmptyStringPtr(string(countsFor)), now); err != nil {
		return fmt.Errorf("stop the seat %s of crew %d: %w", seat, crewID, err)
	}
	if countsFor == "" {
		if _, err := querier.Exec(ctx, `
			UPDATE seat_holds SET ended_at = $3, end_reason = $4
			WHERE crew_id = $1 AND counts_for_key = $2 AND ended_at IS NULL
		`, crewID, string(seat), now, string(domain.SeatHoldFreedByOwner)); err != nil {
			return fmt.Errorf("free the places under the seat %s of crew %d: %w", seat, crewID, err)
		}
		return nil
	}
	if _, err := querier.Exec(ctx, `
		UPDATE seat_holds SET counts_for_key = $3 WHERE crew_id = $1 AND counts_for_key = $2 AND ended_at IS NULL
	`, crewID, string(seat), string(countsFor)); err != nil {
		return fmt.Errorf("count the places under the seat %s of crew %d elsewhere: %w", seat, crewID, err)
	}
	return nil
}

func (r *CrewRepo) StopCrewLaunchedHolds(ctx context.Context, crewID int64, now time.Time) (map[domain.SeatKey][]int64, error) {
	querier := QuerierFromContext(ctx, r.pool)
	var cancelIDs []int64
	if err := eachRow(ctx, querier, func(rows pgx.Rows) error {
		var actionID int64
		if err := rows.Scan(&actionID); err != nil {
			return err
		}
		cancelIDs = append(cancelIDs, actionID)
		return nil
	}, `
		WITH target AS (
			SELECT a.id
			FROM actions a
			JOIN seat_holds h ON h.action_id = a.id
			WHERE h.crew_id = $1 AND h.ended_at IS NULL AND h.lineage_id IS NULL AND a.state = 'requested'
			FOR UPDATE OF a, h
		)
		UPDATE seat_holds h
		SET ended_at = $2, end_reason = $3
		FROM target
		WHERE h.action_id = target.id AND h.ended_at IS NULL AND h.lineage_id IS NULL
		RETURNING h.action_id
	`, crewID, now, string(domain.SeatHoldStopped)); err != nil {
		return nil, fmt.Errorf("end unclaimed launch reservations of crew %d: %w", crewID, err)
	}
	if len(cancelIDs) > 0 {
		if err := cancelActionsWithReason(ctx, querier, r.crypto, `a.state = 'requested' AND a.id = ANY($1::bigint[])`, []any{cancelIDs}, "crew_removed", now); err != nil {
			return nil, fmt.Errorf("cancel unclaimed launches of crew %d: %w", crewID, err)
		}
	}
	seats := map[int64]domain.SeatKey{}
	if err := eachRow(ctx, querier, func(rows pgx.Rows) error {
		var seat string
		var lineageID *int64
		if err := rows.Scan(&seat, &lineageID); err != nil {
			return err
		}
		if lineageID != nil {
			seats[*lineageID] = domain.SeatKey(seat)
		}
		return nil
	}, `
		UPDATE seat_holds
		SET stops_since = COALESCE(stops_since, $2)
		WHERE crew_id = $1 AND ended_at IS NULL AND action_id IS NOT NULL
		RETURNING COALESCE(seat_key, counts_for_key, ''), lineage_id
	`, crewID, now); err != nil {
		return nil, fmt.Errorf("stop launched sessions of crew %d: %w", crewID, err)
	}
	stopped := map[domain.SeatKey][]int64{}
	if len(seats) == 0 {
		return stopped, nil
	}
	if err := eachRow(ctx, querier, func(rows pgx.Rows) error {
		var lineageID, sessionID int64
		if err := rows.Scan(&lineageID, &sessionID); err != nil {
			return err
		}
		stopped[seats[lineageID]] = append(stopped[seats[lineageID]], sessionID)
		return nil
	}, `
		SELECT id, current_session_id FROM session_lineages WHERE id = ANY($1::bigint[]) ORDER BY id
	`, slices.Collect(maps.Keys(seats))); err != nil {
		return nil, fmt.Errorf("list stopping sessions of crew %d: %w", crewID, err)
	}
	return stopped, nil
}

func (r *CrewRepo) ListStoppingSessions(ctx context.Context, askedBefore time.Time) ([]domain.StoppingSession, error) {
	var stopping []domain.StoppingSession
	if err := eachRow(ctx, QuerierFromContext(ctx, r.pool), func(rows pgx.Rows) error {
		var session domain.StoppingSession
		var isCrewRemoved bool
		if err := rows.Scan(&session.SessionID, &session.CrewID, &session.OwnerUserID, &isCrewRemoved); err != nil {
			return err
		}
		if isCrewRemoved {
			session.Reason = "its crew was dissolved"
		}
		stopping = append(stopping, session)
		return nil
	}, `
		SELECT l.current_session_id, h.crew_id, st.owner_user_id, c.removed_at IS NOT NULL
		FROM seat_holds h
		JOIN session_lineages l ON l.id = h.lineage_id
		JOIN crews c ON c.id = h.crew_id
		JOIN structures st ON st.id = c.structure_id
		WHERE h.stops_since IS NOT NULL AND h.ended_at IS NULL
		  AND NOT EXISTS (
		      SELECT 1 FROM actions act
		      WHERE act.target_session_id = l.current_session_id AND act.type = $2
		        AND (act.state IN ('requested', 'in_progress') OR act.requested_at > $1))
		ORDER BY h.id
	`, askedBefore, string(domain.ActionTypeSessionTerminate)); err != nil {
		return nil, fmt.Errorf("list the sessions whose seat left the plan: %w", err)
	}
	return stopping, nil
}
