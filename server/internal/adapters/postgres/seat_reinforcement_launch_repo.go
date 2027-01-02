package postgres

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"odea/server/internal/domain"
)

func (r *OrchestrationRepo) reserveReinforcementSeat(ctx context.Context, querier Querier, launch domain.SeatLaunch, now time.Time) (*domain.LaunchedSeat, error) {
	if err := lockOwnedCrew(ctx, querier, launch.OwnerUserID, launch.CrewID); err != nil {
		return nil, err
	}
	observations := StructureObservationRepo{pool: r.pool, crypto: r.crypto, levels: r}
	work, isWorking, err := observations.ReadCrewWork(ctx, launch.CrewID, domain.AskedGesture{})
	if err != nil {
		return nil, err
	}
	if !isWorking {
		return nil, domain.ErrReinforcementNotNeeded
	}
	crews := &CrewRepo{pool: r.pool, crypto: r.crypto}
	awaited, err := crews.ListAwaitedRequests(ctx, launch.CrewID)
	if err != nil {
		return nil, err
	}
	claimed, err := listClaimedCallingRequests(ctx, querier, launch.CrewID)
	if err != nil {
		return nil, err
	}
	decision, err := findReinforcementDecision(work.SeatReinforcements(awaited, claimed), launch.Seat)
	if err != nil {
		return nil, err
	}
	callingID := resolveCallingRequestID(launch, decision, awaited, claimed)
	origin := decision.Origin(work)
	reserved := &domain.LaunchedSeat{SeatHold: domain.SeatHold{
		CrewID: launch.CrewID, Seat: launch.Seat, ActionID: &launch.ActionID, StructureOrigin: &origin, StartedAt: now,
	}}
	holdID, err := insertSeatHold(ctx, querier, reserved.SeatHold)
	if err != nil {
		return nil, err
	}
	reserved.ID = holdID
	if _, err := querier.Exec(ctx, `
		INSERT INTO crew_launches (action_id, crew_id, structure_id, version_number, plan_object, plan_key, plan_constraint, calling_request_id)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
	`, launch.ActionID, origin.CrewID, origin.StructureID, origin.Version, string(origin.Kind), origin.Key, origin.Constraint, positiveInt64Ptr(&callingID)); err != nil {
		return nil, fmt.Errorf("record structure origin of reinforcement launch %d: %w", launch.ActionID, err)
	}
	if _, err := querier.Exec(ctx, `
		DELETE FROM seat_reinforcement_alerts WHERE crew_id = $1 AND seat_key = $2
	`, launch.CrewID, string(launch.Seat)); err != nil {
		return nil, fmt.Errorf("clear reinforcement alert for seat %s in crew %d: %w", launch.Seat, launch.CrewID, err)
	}
	return reserved, nil
}

func (r *OrchestrationRepo) reserveFillSeat(ctx context.Context, querier Querier, launch domain.SeatLaunch, now time.Time) (*domain.LaunchedSeat, error) {
	if err := lockOwnedCrew(ctx, querier, launch.OwnerUserID, launch.CrewID); err != nil {
		return nil, err
	}
	observations := StructureObservationRepo{pool: r.pool, crypto: r.crypto, levels: r}
	work, isWorking, err := observations.ReadCrewWork(ctx, launch.CrewID, domain.AskedGesture{})
	if err != nil {
		return nil, err
	}
	if !isWorking {
		return nil, domain.ErrCrewFillNotNeeded
	}
	if err := work.CheckFillSeat(launch.Seat); err != nil {
		return nil, err
	}
	origin := domain.CrewFillOrigin(work, launch.Seat)
	reserved := &domain.LaunchedSeat{SeatHold: domain.SeatHold{
		CrewID: launch.CrewID, Seat: launch.Seat, ActionID: &launch.ActionID, StructureOrigin: &origin, StartedAt: now,
	}}
	holdID, err := insertSeatHold(ctx, querier, reserved.SeatHold)
	if err != nil {
		return nil, err
	}
	reserved.ID = holdID
	if _, err := querier.Exec(ctx, `
		INSERT INTO crew_launches (action_id, crew_id, structure_id, version_number, plan_object, plan_key, plan_constraint, calling_request_id)
		VALUES ($1, $2, $3, $4, $5, $6, $7, NULL)
	`, launch.ActionID, origin.CrewID, origin.StructureID, origin.Version, string(origin.Kind), origin.Key, origin.Constraint); err != nil {
		return nil, fmt.Errorf("record structure origin of fill launch %d: %w", launch.ActionID, err)
	}
	return reserved, nil
}

func findReinforcementDecision(decisions []domain.SeatReinforcement, seat domain.SeatKey) (*domain.SeatReinforcement, error) {
	for index := range decisions {
		if decisions[index].Seat.Key != seat {
			continue
		}
		decision := &decisions[index]
		switch decision.Step {
		case domain.ReinforcementStepLaunch:
			return decision, nil
		case domain.ReinforcementStepTellAbove:
			if decision.Reason == domain.ReinforcementNoPlace {
				return nil, domain.ErrReinforcementNoPlace
			}
			return nil, domain.ErrReinforcementNotNeeded
		default:
			return nil, domain.ErrReinforcementNotNeeded
		}
	}
	return nil, domain.ErrReinforcementNotNeeded
}

func resolveCallingRequestID(launch domain.SeatLaunch, decision *domain.SeatReinforcement, awaited []domain.AwaitedRequest, claimed map[int64]bool) int64 {
	callingID := decision.CallingRequest.Request.MessageID
	if launch.Reinforcement.CallingRequestID == nil || *launch.Reinforcement.CallingRequestID <= 0 {
		return callingID
	}
	preferred := *launch.Reinforcement.CallingRequestID
	if claimed[preferred] {
		return callingID
	}
	for _, request := range awaited {
		if request.Request.MessageID != preferred || request.IsStopping || request.IsHolderGone || request.HolderPause.IsWaiting {
			continue
		}
		if request.Holder.Hold.CrewID == launch.CrewID && request.Holder.Hold.Seat == launch.Seat {
			return preferred
		}
	}
	return callingID
}

func handCallingRequest(ctx context.Context, pool *pgxpool.Pool, querier Querier, crypto contentCrypto, sessionID int64, now time.Time) error {
	var crewID, ownerUserID, callingRequestID, threadID int64
	var seatText, sessionAddress string
	err := querier.QueryRow(ctx, `
		SELECT h.crew_id, st.owner_user_id, h.seat_key, cl.calling_request_id, m.thread_id,
		       a.name || '@' || mach.name || '#' || s.code
		FROM sessions s
		JOIN agents a ON a.id = s.agent_id
		JOIN machines mach ON mach.id = a.machine_id
		JOIN session_lineages l ON l.id = s.lineage_id AND l.current_session_id = s.id
		JOIN seat_holds h ON h.lineage_id = l.id AND h.seat_key IS NOT NULL AND h.ended_at IS NULL
		JOIN crew_launches cl ON cl.action_id = h.action_id AND cl.calling_request_id IS NOT NULL
		JOIN crews c ON c.id = h.crew_id AND c.removed_at IS NULL
		JOIN structures st ON st.id = c.structure_id
		JOIN messages m ON m.id = cl.calling_request_id AND m.kind = 'request' AND m.deleted_at IS NULL AND m.withdrawn_at IS NULL
		JOIN threads t ON t.id = m.thread_id AND t.state = 'open' AND t.archived_at IS NULL
		WHERE s.id = $1 AND s.ended_at IS NULL
		  AND NOT EXISTS (SELECT 1 FROM sessions earlier WHERE earlier.lineage_id = s.lineage_id AND earlier.id < s.id)
		LIMIT 1
	`, sessionID).Scan(&crewID, &ownerUserID, &seatText, &callingRequestID, &threadID, &sessionAddress)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read calling request for reinforcement session %d: %w", sessionID, err)
	}
	var fromSessions []int64
	if err := eachRow(ctx, querier, func(rows pgx.Rows) error {
		var holderSessionID int64
		if err := rows.Scan(&holderSessionID); err != nil {
			return err
		}
		fromSessions = append(fromSessions, holderSessionID)
		return nil
	}, `
		SELECT DISTINCT rs.session_id
		FROM request_statuses rs
		JOIN messages m ON m.id = rs.message_id
		JOIN sessions holder ON holder.id = rs.session_id
		JOIN seat_holds held ON held.crew_id = $2 AND held.seat_key = $3 AND held.lineage_id = holder.lineage_id AND held.ended_at IS NULL
		WHERE rs.message_id = $1 AND rs.session_id IS NOT NULL AND rs.session_id <> $4
		  AND rs.left_at IS NULL AND `+openRequestRowSQL("m", "rs")+`
		ORDER BY rs.session_id
	`, callingRequestID, crewID, seatText, sessionID); err != nil {
		return fmt.Errorf("find current holders of calling request %d: %w", callingRequestID, err)
	}
	if len(fromSessions) == 0 {
		return nil
	}
	crews := &CrewRepo{pool: pool, crypto: crypto}
	passed, err := crews.PassRequests(ctx, domain.SeatRequestPass{
		OwnerUserID:  ownerUserID,
		MessageIDs:   []int64{callingRequestID},
		FromSessions: fromSessions,
		ToSession:    sessionID,
	}, now)
	if err != nil || len(passed) == 0 {
		return err
	}
	if _, err := querier.Exec(ctx, `
		UPDATE thread_participants
		SET reads_from = LEAST(reads_from, $3)
		WHERE session_id = $1 AND thread_id = $2 AND reads_from > $3
	`, sessionID, threadID, callingRequestID); err != nil {
		return fmt.Errorf("align thread reads_from for calling request %d: %w", callingRequestID, err)
	}
	if _, err := querier.Exec(ctx, `
		UPDATE thread_receipts
		SET received_upto = LEAST(received_upto, $3)
		WHERE session_id = $1 AND thread_id = $2 AND received_upto >= $4
	`, sessionID, threadID, callingRequestID-1, callingRequestID); err != nil {
		return fmt.Errorf("rewind standing thread receipt for calling request %d: %w", callingRequestID, err)
	}
	seat, _, err := readCrewSeat(ctx, querier, crypto, ownerUserID, crewID, domain.SeatKey(seatText))
	if err != nil {
		return err
	}
	seatName := cmp.Or(seat.Name, seatText)
	if err := signalCurrentRelay(ctx, querier, crypto, sessionID, domain.ReinforcementReceivedLine(seatName, callingRequestID, threadID), now); err != nil {
		return err
	}
	handedLine := domain.ReinforcementHandedLine(sessionAddress, callingRequestID, threadID)
	for _, formerID := range fromSessions {
		if err := signalRelay(ctx, querier, crypto, formerID, keepsItsPlaceSQL, handedLine, now); err != nil {
			return err
		}
	}
	return nil
}

func (r *OrchestrationRepo) attachActionStructureOrigins(ctx context.Context, actions ...*domain.Action) error {
	if len(actions) == 0 {
		return nil
	}
	ids := make([]int64, 0, len(actions))
	byID := make(map[int64][]*domain.Action, len(actions))
	for _, act := range actions {
		if act == nil || act.ID <= 0 {
			continue
		}
		if _, seen := byID[act.ID]; !seen {
			ids = append(ids, act.ID)
		}
		byID[act.ID] = append(byID[act.ID], act)
	}
	if len(ids) == 0 {
		return nil
	}
	if err := eachRow(ctx, QuerierFromContext(ctx, r.pool), func(rows pgx.Rows) error {
		var actionID, ownerUserID int64
		var origin domain.StructureOrigin
		var kind string
		if err := rows.Scan(&actionID, &origin.CrewID, &origin.StructureID, &origin.Version, &kind, &origin.Key, &origin.Constraint, &ownerUserID); err != nil {
			return err
		}
		origin.Kind = domain.StructureObject(kind)
		for _, target := range byID[actionID] {
			copied := origin
			target.StructureOrigin = &copied
			target.OriginAudience = domain.CrewAudience{OwnerUserID: ownerUserID}
		}
		return nil
	}, `
		SELECT cl.action_id, cl.crew_id, cl.structure_id, cl.version_number, cl.plan_object, cl.plan_key, cl.plan_constraint, st.owner_user_id
		FROM crew_launches cl
		JOIN structures st ON st.id = cl.structure_id
		WHERE cl.action_id = ANY($1::bigint[])
	`, ids); err != nil {
		return fmt.Errorf("read structure origins of launch actions: %w", err)
	}
	return nil
}
