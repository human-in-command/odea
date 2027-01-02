package postgres

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
	structuresports "odea/server/internal/ports/structures"
)

var (
	_ structuresports.SeatOccupantRepository = (*CrewRepo)(nil)
	_ structuresports.SeatReleaseRepository  = (*CrewRepo)(nil)
)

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
	var occupancy domain.SeatOccupancy
	err := querier.QueryRow(ctx, `
		SELECT l.id, l.current_session_id FROM sessions s JOIN session_lineages l ON l.id = s.lineage_id
		WHERE s.id = $1 AND EXISTS (SELECT 1 FROM seat_holds h WHERE h.lineage_id = l.id AND h.crew_id = $2 AND h.ended_at IS NULL)
		FOR NO KEY UPDATE OF l
	`, sessionID, crewID).Scan(&occupancy.Lineage, &occupancy.SessionID)
	if err == nil {
		var seat string
		err = querier.QueryRow(ctx, `
			SELECT h.id, COALESCE(h.seat_key, ''), h.stops_since IS NOT NULL FROM seat_holds h
			WHERE h.lineage_id = $1 AND h.crew_id = $2 AND h.ended_at IS NULL
			FOR NO KEY UPDATE OF h
		`, occupancy.Lineage, crewID).Scan(&occupancy.HoldID, &seat, &occupancy.IsStopping)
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
	querier := QuerierFromContext(ctx, r.pool)
	var threads []domain.SeatStandingThread
	if err := eachRow(ctx, querier, func(rows pgx.Rows) error {
		var thread domain.SeatStandingThread
		var subject string
		var keyID *string
		if err := rows.Scan(&thread.ThreadID, &subject, &keyID, &thread.WasThereBeforeLink); err != nil {
			return err
		}
		var err error
		thread.Subject, err = r.crypto.readOptionalThreadText(thread.ThreadID, "subject", keyID, &subject)
		threads = append(threads, thread)
		return err
	}, `
		SELECT t.id, t.subject, t.content_key_id, `+thereBeforeLinkSQL("present")+`
		FROM crew_threads ct
		JOIN threads t ON t.id = ct.thread_id
		JOIN thread_participants present ON present.thread_id = t.id AND present.session_id = $2
		WHERE ct.crew_id = $1 AND ct.plan_object = 'thread' AND ct.left_plan_at IS NULL
		ORDER BY t.id
	`, crewID, sessionID); err != nil {
		return nil, fmt.Errorf("list the standing threads of session %d in crew %d: %w", sessionID, crewID, err)
	}
	invited, err := listInvitedThreads(ctx, querier, sessionID, threads)
	for index := range threads {
		threads[index].IsInvited = invited[threads[index].ThreadID]
	}
	return threads, err
}

func listInvitedThreads(ctx context.Context, querier Querier, sessionID int64, threads []domain.SeatStandingThread) (map[int64]bool, error) {
	threadIDs := make([]int64, 0, len(threads))
	for _, thread := range threads {
		threadIDs = append(threadIDs, thread.ThreadID)
	}
	invited := map[int64]bool{}
	if err := eachRow(ctx, querier, func(rows pgx.Rows) error {
		var threadID int64
		var event domain.MessageEvent
		var eventData []byte
		var relays []int64
		if err := rows.Scan(&threadID, &event, &eventData, &relays); err != nil {
			return err
		}
		facts, err := readReplayKeys[replayEventFacts](eventData)
		if err != nil || !slices.Contains(relays, facts.SessionID) {
			return err
		}
		if event != domain.MessageEventInvited || facts.isRequested() {
			invited[threadID] = event == domain.MessageEventInvited
		}
		return nil
	}, `
		WITH kin AS (
			SELECT relay.id FROM sessions held JOIN sessions relay ON relay.id = held.id OR relay.lineage_id = held.lineage_id
			WHERE held.id = $2
		)
		SELECT moved.thread_id, moved.event, moved.facts, ARRAY(SELECT kin.id FROM kin)
		FROM (
			SELECT m.thread_id, m.event, `+replayKeysSQL("m.event_data", replayEventKeys)+` AS facts, m.created_at AS moved_at
			FROM messages m
			WHERE m.thread_id = ANY($1::bigint[]) AND m.kind = 'system' AND m.event IN ('joined', 'left', 'removed', 'invited')
			UNION ALL
			SELECT agreed.thread_id, 'invited', jsonb_build_object('session_id', agreed.target_session_id), agreed.decided_at
			FROM pending_agent_invites agreed
			WHERE agreed.thread_id = ANY($1::bigint[]) AND agreed.target_session_id IN (SELECT kin.id FROM kin)
			  AND agreed.state IN ($3, $4)
		) moved
		ORDER BY moved.moved_at, moved.event = 'invited' DESC
	`, threadIDs, sessionID, string(domain.PendingInviteStateApprovedThread), string(domain.PendingInviteStateApprovedTeam)); err != nil {
		return nil, fmt.Errorf("find where session %d was invited: %w", sessionID, err)
	}
	return invited, nil
}

func (r *CrewRepo) TellFreedSession(ctx context.Context, sessionID int64, line string, now time.Time) error {
	return signalRelay(ctx, QuerierFromContext(ctx, r.pool), r.crypto, sessionID, keepsItsPlaceSQL, line, now)
}
