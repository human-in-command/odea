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

var _ structuresports.SeatOccupantRepository = (*CrewRepo)(nil)

func (r *CrewRepo) ListSeatOccupants(ctx context.Context, crewIDs []int64) ([]domain.SeatOccupant, error) {
	var occupants []domain.SeatOccupant
	if err := eachRow(ctx, QuerierFromContext(ctx, r.pool), func(rows pgx.Rows) error {
		var occupant domain.SeatOccupant
		var seat string
		if err := rows.Scan(&occupant.CrewID, &seat, &occupant.SessionID, &occupant.Code, &occupant.DisplayName, &occupant.Repo, &occupant.Machine,
			&occupant.Deliverer, &occupant.HeartbeatAt, &occupant.LastSeenAt, &occupant.EndedAt, &occupant.DeliveryBlocked, &occupant.IsAsleep); err != nil {
			return err
		}
		occupant.Seat = domain.SeatKey(seat)
		occupants = append(occupants, occupant)
		return nil
	}, `
		SELECT h.crew_id, h.seat_key, held.id, held.code, COALESCE(NULLIF(held.role, ''), held.code), COALESCE(NULLIF(a.repo, ''), 'aucun'), m.name,
		       sd.deliverer, sd.heartbeat_at, held.last_seen_at, held.ended_at, COALESCE(held.delivery_blocked, ''),
		       COALESCE((SELECT ho.state = 'hibernated' FROM handoffs ho
		                 WHERE ho.session_id = held.id AND ho.state IN ('handoff_note', 'launch', 'hibernated')
		                 ORDER BY ho.id DESC LIMIT 1), FALSE)
		FROM seat_holds h
		JOIN session_lineages l ON l.id = h.lineage_id
		JOIN sessions held ON held.id = l.current_session_id
		JOIN agents a ON a.id = held.agent_id
		JOIN machines m ON m.id = a.machine_id
		LEFT JOIN session_deliverers sd ON sd.session_id = held.id
		WHERE h.crew_id = ANY($1::bigint[]) AND h.seat_key IS NOT NULL AND h.ended_at IS NULL AND h.stops_since IS NULL
		ORDER BY h.started_at, h.id
	`, crewIDs); err != nil {
		return nil, fmt.Errorf("list who holds the seats of crews %v: %w", crewIDs, err)
	}
	return occupants, nil
}

func (r *CrewRepo) LockSeatOccupancy(ctx context.Context, crewID, sessionID int64) (domain.SeatOccupancy, error) {
	querier, locking := TxFromContext(ctx)
	if !locking {
		return domain.SeatOccupancy{}, fmt.Errorf("lock the seat of session %d: the lock needs a transaction", sessionID)
	}
	var lineageID int64
	var occupancy domain.SeatOccupancy
	err := querier.QueryRow(ctx, `
		SELECT l.id, l.current_session_id FROM sessions s JOIN session_lineages l ON l.id = s.lineage_id
		WHERE s.id = $1
		FOR NO KEY UPDATE OF l
	`, sessionID).Scan(&lineageID, &occupancy.SessionID)
	if err == nil {
		var seat string
		err = querier.QueryRow(ctx, `
			SELECT h.id, COALESCE(h.seat_key, ''), h.stops_since IS NOT NULL FROM seat_holds h
			WHERE h.lineage_id = $1 AND h.crew_id = $2 AND h.ended_at IS NULL
			FOR NO KEY UPDATE OF h
		`, lineageID, crewID).Scan(&occupancy.HoldID, &seat, &occupancy.IsStopping)
		occupancy.Seat = domain.SeatKey(seat)
	}
	if errors.Is(err, pgx.ErrNoRows) {
		err = domain.ErrNotFound
	}
	if err != nil {
		return domain.SeatOccupancy{}, fmt.Errorf("lock the seat of session %d in crew %d: %w", sessionID, crewID, err)
	}
	return occupancy, nil
}

func (r *CrewRepo) ListSeatStandingThreads(ctx context.Context, crewID, sessionID int64) ([]domain.SeatStandingThread, error) {
	var threads []domain.SeatStandingThread
	if err := eachRow(ctx, QuerierFromContext(ctx, r.pool), func(rows pgx.Rows) error {
		var thread domain.SeatStandingThread
		var subject string
		var keyID *string
		if err := rows.Scan(&thread.ThreadID, &subject, &keyID, &thread.IsInvited); err != nil {
			return err
		}
		var err error
		thread.Subject, err = r.crypto.readOptionalThreadText(thread.ThreadID, "subject", keyID, &subject)
		threads = append(threads, thread)
		return err
	}, `
		WITH kin AS (
			SELECT relay.id FROM sessions held JOIN sessions relay ON relay.id = held.id OR relay.lineage_id = held.lineage_id
			WHERE held.id = $2
		)
		SELECT t.id, t.subject, t.content_key_id, COALESCE(latest.is_invited, FALSE)
		FROM crew_threads ct
		JOIN threads t ON t.id = ct.thread_id
		LEFT JOIN LATERAL (
			SELECT entry.is_invited
			FROM (
				SELECT moved.created_at AS moved_at, moved.event = 'invited' AS is_invited
				FROM messages moved
				WHERE moved.thread_id = t.id AND moved.kind = 'system'
				  AND moved.event_data ->> 'session_id' IN (SELECT kin.id::text FROM kin)
				  AND (moved.event IN ('joined', 'left', 'removed')
				       OR (moved.event = 'invited' AND COALESCE(moved.event_data ->> 'cause', '') IN ('', $3)))
				UNION ALL
				SELECT agreed.decided_at, TRUE
				FROM pending_agent_invites agreed
				WHERE agreed.thread_id = t.id AND agreed.target_session_id IN (SELECT kin.id FROM kin)
				  AND agreed.state IN ($4, $5)
			) entry
			ORDER BY entry.moved_at DESC, entry.is_invited
			LIMIT 1
		) latest ON TRUE
		WHERE ct.crew_id = $1 AND ct.plan_object = 'thread' AND ct.left_plan_at IS NULL
		  AND EXISTS (SELECT 1 FROM thread_participants present WHERE present.thread_id = t.id AND present.session_id = $2)
		ORDER BY t.id
	`, crewID, sessionID, string(domain.InviteCauseRequested), string(domain.PendingInviteStateApprovedThread), string(domain.PendingInviteStateApprovedTeam)); err != nil {
		return nil, fmt.Errorf("list the standing threads of session %d in crew %d: %w", sessionID, crewID, err)
	}
	return threads, nil
}

func (r *CrewRepo) TellFreedSession(ctx context.Context, sessionID int64, line string, now time.Time) error {
	return signalRelay(ctx, QuerierFromContext(ctx, r.pool), r.crypto, sessionID, keepsItsPlaceSQL, line, now)
}
