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
	sessionports "odea/server/internal/ports/session"
	structuresports "odea/server/internal/ports/structures"
	uiports "odea/server/internal/ports/ui"
)

var (
	_ structuresports.SeatReinforcementRepository = (*CrewRepo)(nil)
	_ structuresports.ReinforcementIdleRepository = (*CrewRepo)(nil)
	_ sessionports.SessionOriginRepository        = (*CrewRepo)(nil)
	_ uiports.SessionOriginRepository             = (*CrewRepo)(nil)
)

func (r *CrewRepo) ListClaimedCallingRequests(ctx context.Context, crewID int64) (map[int64]bool, error) {
	return listClaimedCallingRequests(ctx, QuerierFromContext(ctx, r.pool), crewID)
}

func listClaimedCallingRequests(ctx context.Context, querier Querier, crewID int64) (map[int64]bool, error) {
	claimed := map[int64]bool{}
	if err := eachRow(ctx, querier, func(rows pgx.Rows) error {
		var messageID int64
		if err := rows.Scan(&messageID); err != nil {
			return err
		}
		claimed[messageID] = true
		return nil
	}, `
		SELECT cl.calling_request_id
		FROM crew_launches cl
		JOIN seat_holds h ON h.action_id = cl.action_id
		WHERE cl.crew_id = $1
		  AND cl.calling_request_id IS NOT NULL
		  AND h.ended_at IS NULL
		  AND h.lineage_id IS NULL
	`, crewID); err != nil {
		return nil, fmt.Errorf("list calling requests claimed in crew %d: %w", crewID, err)
	}
	return claimed, nil
}

func (r *CrewRepo) ReadReinforcementSources(ctx context.Context, ownerUserID, crewID int64, seat domain.SeatKey) (string, []domain.ReinforcementHolder, []domain.ReinforcementMachine, error) {
	querier := QuerierFromContext(ctx, r.pool)
	var crewRepo string
	err := querier.QueryRow(ctx, `
		SELECT COALESCE(repo.display_name, '')
		FROM crews c
		LEFT JOIN repositories repo ON repo.id = c.repository_id
		WHERE c.id = $1 AND c.removed_at IS NULL
	`, crewID).Scan(&crewRepo)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return "", nil, nil, fmt.Errorf("read repository of crew %d: %w", crewID, err)
	}
	var holders []domain.ReinforcementHolder
	if err := eachRow(ctx, querier, func(rows pgx.Rows) error {
		var holder domain.ReinforcementHolder
		if err := rows.Scan(&holder.MachineID, &holder.MachineName, &holder.Repo, &holder.CWD); err != nil {
			return err
		}
		holders = append(holders, holder)
		return nil
	}, `
		SELECT m.id, m.name, COALESCE(a.repo, ''), COALESCE(relay.cwd, '')
		FROM seat_holds h
		JOIN session_lineages l ON l.id = h.lineage_id
		JOIN sessions relay ON relay.id = l.current_session_id
		JOIN agents a ON a.id = relay.agent_id
		JOIN machines m ON m.id = a.machine_id
		WHERE h.crew_id = $1 AND h.seat_key = $2 AND h.ended_at IS NULL AND h.stops_since IS NULL
		  AND m.retired_at IS NULL
		ORDER BY relay.ended_at IS NULL DESC, h.started_at, h.id
	`, crewID, string(seat)); err != nil {
		return "", nil, nil, fmt.Errorf("list holders of seat %s in crew %d: %w", seat, crewID, err)
	}
	var machines []domain.ReinforcementMachine
	if err := eachRow(ctx, querier, func(rows pgx.Rows) error {
		var machine domain.ReinforcementMachine
		if err := rows.Scan(&machine.MachineID, &machine.MachineName, &machine.ConnectorSeenAt, &machine.SessionSeenAt); err != nil {
			return err
		}
		machines = append(machines, machine)
		return nil
	}, `
		SELECT m.id, m.name,
		       `+connectorLastSeenSQL+`,
		       (SELECT MAX(s.last_seen_at) FROM sessions s JOIN agents a ON a.id = s.agent_id
		        WHERE a.machine_id = m.id AND s.ended_at IS NULL)
		FROM machines m
		WHERE m.owner_user_id = $1 AND m.kind = 'machine' AND NOT m.is_interface AND m.retired_at IS NULL
		ORDER BY m.id
	`, ownerUserID); err != nil {
		return "", nil, nil, fmt.Errorf("list machines for reinforcement of owner %d: %w", ownerUserID, err)
	}
	return crewRepo, holders, machines, nil
}

func (r *CrewRepo) GetReinforcementAlert(ctx context.Context, crewID int64, seat domain.SeatKey) (*domain.ReinforcementAlert, error) {
	var alert domain.ReinforcementAlert
	var reason string
	err := QuerierFromContext(ctx, r.pool).QueryRow(ctx, `
		SELECT reason, told_at, told_session_id
		FROM seat_reinforcement_alerts
		WHERE crew_id = $1 AND seat_key = $2
	`, crewID, string(seat)).Scan(&reason, &alert.ToldAt, &alert.ToldSessionID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read reinforcement alert for seat %s in crew %d: %w", seat, crewID, err)
	}
	alert.CrewID, alert.Seat, alert.Reason = crewID, seat, domain.ReinforcementReason(reason)
	return &alert, nil
}

func (r *CrewRepo) SaveReinforcementAlert(ctx context.Context, alert domain.ReinforcementAlert) error {
	if _, err := QuerierFromContext(ctx, r.pool).Exec(ctx, `
		INSERT INTO seat_reinforcement_alerts (crew_id, seat_key, reason, told_at, told_session_id)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (crew_id, seat_key)
		DO UPDATE SET reason = EXCLUDED.reason, told_at = EXCLUDED.told_at, told_session_id = EXCLUDED.told_session_id
	`, alert.CrewID, string(alert.Seat), string(alert.Reason), alert.ToldAt, alert.ToldSessionID); err != nil {
		return fmt.Errorf("save reinforcement alert for seat %s in crew %d: %w", alert.Seat, alert.CrewID, err)
	}
	return nil
}

func (r *CrewRepo) ClearReinforcementAlert(ctx context.Context, crewID int64, seat domain.SeatKey) error {
	if _, err := QuerierFromContext(ctx, r.pool).Exec(ctx, `
		DELETE FROM seat_reinforcement_alerts WHERE crew_id = $1 AND seat_key = $2
	`, crewID, string(seat)); err != nil {
		return fmt.Errorf("clear reinforcement alert for seat %s in crew %d: %w", seat, crewID, err)
	}
	return nil
}

func (r *CrewRepo) ListReinforcementIdleCandidates(ctx context.Context, crewID int64, askedBefore time.Time) ([]domain.ReinforcementIdleCandidate, error) {
	var candidates []domain.ReinforcementIdleCandidate
	if err := eachRow(ctx, QuerierFromContext(ctx, r.pool), func(rows pgx.Rows) error {
		var candidate domain.ReinforcementIdleCandidate
		var seat string
		if err := rows.Scan(
			&candidate.HoldID, &candidate.ActionID, &candidate.CrewID, &candidate.OwnerUserID,
			&seat, &candidate.SessionID, &candidate.LineageID, &candidate.IdleSince,
			&candidate.HasOpenRequest, &candidate.HasActiveThread, &candidate.HasActiveHandoff, &candidate.LastSpokeAt,
		); err != nil {
			return err
		}
		candidate.Seat = domain.SeatKey(seat)
		candidates = append(candidates, candidate)
		return nil
	}, `
		SELECT h.id, cl.action_id, h.crew_id, st.owner_user_id, h.seat_key, relay.id, h.lineage_id, cl.idle_since,
		       EXISTS (
		           SELECT 1
		           FROM request_statuses rs
		           JOIN sessions mine ON mine.id = rs.session_id AND mine.lineage_id = h.lineage_id
		           JOIN messages m ON m.id = rs.message_id AND m.kind = 'request' AND m.deleted_at IS NULL AND m.withdrawn_at IS NULL
		           JOIN threads t ON t.id = m.thread_id AND t.state = 'open' AND t.archived_at IS NULL
		           WHERE rs.left_at IS NULL AND `+openRequestRowSQL("m", "rs")+`
		       ),
		       EXISTS (
		           SELECT 1
		           FROM thread_participants tp
		           JOIN threads t ON t.id = tp.thread_id
		           WHERE tp.session_id = relay.id AND t.state = 'open'
		             AND NOT EXISTS (
		                 SELECT 1 FROM crew_threads ct
		                 WHERE ct.crew_id = h.crew_id AND ct.thread_id = t.id
		                   AND ct.plan_object = 'thread' AND ct.left_plan_at IS NULL
		             )
		       ),
		       EXISTS (
		           SELECT 1
		           FROM handoffs ho
		           WHERE ho.session_id = relay.id AND ho.state IN ('handoff_note', 'launch')
		       ),
		       (
		           SELECT max(said.created_at)
		           FROM messages said
		           JOIN sessions mine ON mine.id = said.author_session AND mine.lineage_id = h.lineage_id
		           WHERE said.kind <> 'system' AND said.deleted_at IS NULL
		       )
		FROM seat_holds h
		JOIN LATERAL (
		    SELECT cl.action_id, cl.idle_since
		    FROM crew_launches cl
		    WHERE cl.action_id = h.action_id
		       OR EXISTS (
		           SELECT 1 FROM seat_holds prev
		           WHERE prev.crew_id = h.crew_id AND prev.lineage_id = h.lineage_id AND prev.action_id = cl.action_id
		       )
		    ORDER BY cl.action_id DESC
		    LIMIT 1
		) cl ON TRUE
		JOIN crews c ON c.id = h.crew_id AND c.removed_at IS NULL
		JOIN structures st ON st.id = c.structure_id
		JOIN session_lineages l ON l.id = h.lineage_id
		JOIN sessions relay ON relay.id = l.current_session_id
		WHERE h.crew_id = $1 AND h.lineage_id IS NOT NULL AND h.seat_key IS NOT NULL
		  AND h.ended_at IS NULL AND h.stops_since IS NULL
		  AND (relay.ended_at IS NULL OR EXISTS (
		      SELECT 1 FROM handoffs asleep WHERE asleep.session_id = relay.id AND asleep.state = 'hibernated'
		  ))
		  AND NOT EXISTS (
		      SELECT 1 FROM actions act
		      WHERE act.target_session_id = relay.id AND act.type = $3
		        AND (act.state IN ('requested', 'in_progress') OR act.requested_at > $2)
		  )
		ORDER BY h.id
	`, crewID, askedBefore, string(domain.ActionTypeSessionTerminate)); err != nil {
		return nil, fmt.Errorf("list reinforcement idle candidates in crew %d: %w", crewID, err)
	}
	return candidates, nil
}

func (r *CrewRepo) SetReinforcementIdleSince(ctx context.Context, actionID int64, idleSince *time.Time) error {
	if _, err := QuerierFromContext(ctx, r.pool).Exec(ctx, `
		UPDATE crew_launches SET idle_since = $2 WHERE action_id = $1
	`, actionID, idleSince); err != nil {
		return fmt.Errorf("update idle mark of reinforcement launch %d: %w", actionID, err)
	}
	return nil
}

func (r *CrewRepo) ListSessionLaunchOrigins(ctx context.Context, sessionIDs []int64, readerSessionID int64) (map[int64]domain.SessionOriginReading, error) {
	origins := map[int64]domain.SessionOriginReading{}
	if len(sessionIDs) == 0 {
		return origins, nil
	}
	if err := eachRow(ctx, QuerierFromContext(ctx, r.pool), func(rows pgx.Rows) error {
		var sessionID int64
		var reading domain.SessionOriginReading
		var kind string
		origin := &reading.Origin
		if err := rows.Scan(
			&sessionID, &origin.CrewID, &origin.StructureID, &origin.Version,
			&kind, &origin.Key, &origin.Constraint,
			&reading.Audience.OwnerUserID, &reading.Audience.HoldsSeat,
		); err != nil {
			return err
		}
		origin.Kind = domain.StructureObject(kind)
		origins[sessionID] = reading
		return nil
	}, `
		SELECT s.id, cl.crew_id, cl.structure_id, cl.version_number, cl.plan_object, cl.plan_key, cl.plan_constraint,
		       st.owner_user_id, `+holdsCrewSeatSQL("cl.crew_id")+`
		FROM sessions s
		JOIN LATERAL (
		    SELECT cl.crew_id, cl.structure_id, cl.version_number, cl.plan_object, cl.plan_key, cl.plan_constraint
		    FROM crew_launches cl
		    WHERE cl.action_id = s.spawn_action_id
		       OR EXISTS (
		           SELECT 1 FROM seat_holds h
		           WHERE h.action_id = cl.action_id AND h.lineage_id = s.lineage_id
		       )
		       OR EXISTS (
		           SELECT 1 FROM actions act
		           WHERE act.id = cl.action_id AND (act.target_session_id = s.id OR act.result_session_id = s.id)
		       )
		    ORDER BY cl.action_id DESC
		    LIMIT 1
		) cl ON TRUE
		JOIN structures st ON st.id = cl.structure_id
		WHERE s.id = ANY($1::bigint[])
	`, sessionIDs, readerSessionID); err != nil {
		return nil, fmt.Errorf("read launch structure origins for sessions: %w", err)
	}
	return origins, nil
}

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
	var decision *domain.SeatReinforcement
	decisions := work.SeatReinforcements(awaited, claimed)
	for index := range decisions {
		if decisions[index].Seat.Key == launch.Seat {
			decision = &decisions[index]
			break
		}
	}
	if decision == nil || decision.Step == domain.ReinforcementStepNothing {
		return nil, domain.ErrReinforcementNotNeeded
	}
	if decision.Step == domain.ReinforcementStepTellAbove {
		return nil, domain.ErrReinforcementNoPlace
	}
	callingID := decision.CallingRequest.Request.MessageID
	if launch.Reinforcement.CallingRequestID != nil && *launch.Reinforcement.CallingRequestID > 0 {
		preferred := *launch.Reinforcement.CallingRequestID
		if !claimed[preferred] {
			for _, request := range awaited {
				if request.Request.MessageID == preferred && !request.IsStopping && !request.IsHolderGone &&
					request.Holder.Hold.CrewID == launch.CrewID && request.Holder.Hold.Seat == launch.Seat {
					callingID = preferred
					break
				}
			}
		}
	}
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
		var actionID int64
		var origin domain.StructureOrigin
		var kind string
		if err := rows.Scan(&actionID, &origin.CrewID, &origin.StructureID, &origin.Version, &kind, &origin.Key, &origin.Constraint); err != nil {
			return err
		}
		origin.Kind = domain.StructureObject(kind)
		for _, target := range byID[actionID] {
			copied := origin
			target.StructureOrigin = &copied
		}
		return nil
	}, `
		SELECT action_id, crew_id, structure_id, version_number, plan_object, plan_key, plan_constraint
		FROM crew_launches
		WHERE action_id = ANY($1::bigint[])
	`, ids); err != nil {
		return fmt.Errorf("read structure origins of launch actions: %w", err)
	}
	return nil
}
