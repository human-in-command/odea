package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
	sessionports "odea/server/internal/ports/session"
	structuresports "odea/server/internal/ports/structures"
	uiports "odea/server/internal/ports/ui"
	"odea/shared/apiv3"
)

var (
	_ structuresports.SeatReinforcementRepository = (*CrewRepo)(nil)
	_ structuresports.CrewFillSourceRepository    = (*CrewRepo)(nil)
	_ structuresports.ReinforcementIdleRepository = (*CrewRepo)(nil)
	_ sessionports.SessionOriginRepository        = (*CrewRepo)(nil)
	_ uiports.SessionOriginRepository             = (*CrewRepo)(nil)
)

func seatHoldEndsGivingBackSQL() string {
	ends := domain.SeatHoldEndsGivingBack()
	quoted := make([]string, len(ends))
	for index, end := range ends {
		quoted[index] = "'" + string(end) + "'"
	}
	return "(" + strings.Join(quoted, ", ") + ")"
}

func holdLaunchActionIDSQL(holdAlias string) string {
	givingBack := seatHoldEndsGivingBackSQL()
	return `COALESCE(` + holdAlias + `.action_id, (
		SELECT prev.action_id
		FROM seat_holds prev
		WHERE prev.crew_id = ` + holdAlias + `.crew_id
		  AND prev.lineage_id = ` + holdAlias + `.lineage_id
		  AND prev.seat_key = ` + holdAlias + `.seat_key
		  AND prev.id < ` + holdAlias + `.id
		  AND prev.action_id IS NOT NULL
		  AND prev.end_reason IN ` + givingBack + `
		  AND NOT EXISTS (
		      SELECT 1 FROM seat_holds between_hold
		      WHERE between_hold.lineage_id = ` + holdAlias + `.lineage_id
		        AND between_hold.id > prev.id
		        AND between_hold.id < ` + holdAlias + `.id
		        AND (between_hold.crew_id IS DISTINCT FROM ` + holdAlias + `.crew_id
		             OR between_hold.seat_key IS DISTINCT FROM ` + holdAlias + `.seat_key
		             OR between_hold.end_reason IS NULL
		             OR between_hold.end_reason NOT IN ` + givingBack + `)
		  )
		ORDER BY prev.id DESC
		LIMIT 1
	))`
}

func autoManagedHoldSQL(holdAlias string) string {
	launchActionID := holdLaunchActionIDSQL(holdAlias)
	return `(
		EXISTS (
			SELECT 1 FROM crew_launches cl
			WHERE cl.action_id = ` + launchActionID + `
			  AND cl.plan_object = 'seat'
			  AND cl.plan_constraint = '` + string(domain.SeatConstraintReinforcement) + `'
		)
		OR EXISTS (
			SELECT 1 FROM actions launch_act
			JOIN sessions req ON req.id = launch_act.requester_session_id
			JOIN seat_holds lh ON lh.crew_id = ` + holdAlias + `.crew_id
			  AND lh.seat_key = ` + holdAlias + `.seat_key
			  AND lh.lineage_id = req.lineage_id
			WHERE launch_act.id = ` + launchActionID + `
			  AND launch_act.requester_session_id IS NOT NULL
			  AND lh.started_at <= launch_act.requested_at
			  AND (lh.ended_at IS NULL OR lh.ended_at > launch_act.requested_at)
		)
	)`
}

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
	holders, err := readReinforcementHolders(ctx, querier, crewID, seat)
	if err != nil {
		return "", nil, nil, err
	}
	machines, err := readReinforcementMachines(ctx, querier, ownerUserID)
	if err != nil {
		return "", nil, nil, err
	}
	return crewRepo, holders, machines, nil
}

func readReinforcementHolders(ctx context.Context, querier Querier, crewID int64, seat domain.SeatKey) ([]domain.ReinforcementHolder, error) {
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
		return nil, fmt.Errorf("list holders of seat %s in crew %d: %w", seat, crewID, err)
	}
	return holders, nil
}

func readReinforcementMachines(ctx context.Context, querier Querier, ownerUserID int64) ([]domain.ReinforcementMachine, error) {
	var machines []domain.ReinforcementMachine
	byID := map[int64]int{}
	if err := eachRow(ctx, querier, func(rows pgx.Rows) error {
		var machine domain.ReinforcementMachine
		if err := rows.Scan(&machine.MachineID, &machine.MachineName, &machine.ConnectorSeenAt, &machine.SessionSeenAt); err != nil {
			return err
		}
		byID[machine.MachineID] = len(machines)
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
		return nil, fmt.Errorf("list machines for reinforcement of owner %d: %w", ownerUserID, err)
	}
	if len(machines) == 0 {
		return machines, nil
	}
	machineIDs := make([]int64, len(machines))
	for index, machine := range machines {
		machineIDs[index] = machine.MachineID
	}
	if err := attachMachineDeclaredRepos(ctx, querier, machineIDs, machines, byID); err != nil {
		return nil, err
	}
	return machines, nil
}

func attachMachineDeclaredRepos(ctx context.Context, querier Querier, machineIDs []int64, machines []domain.ReinforcementMachine, byID map[int64]int) error {
	appendRepo := func(machineID int64, raw string) {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			return
		}
		if idx, found := byID[machineID]; found {
			machines[idx].DeclaredRepos = append(machines[idx].DeclaredRepos, trimmed)
		}
	}
	if err := eachRow(ctx, querier, func(rows pgx.Rows) error {
		var machineID int64
		var rawCaps []byte
		if err := rows.Scan(&machineID, &rawCaps); err != nil {
			return err
		}
		for _, item := range domain.ReadCapabilities(rawCaps).RepositoryEntries() {
			repo, text := apiv3.DecodeStoredRepository(item)
			if text != "" {
				appendRepo(machineID, text)
				continue
			}
			appendRepo(machineID, repo.Name)
			appendRepo(machineID, repo.Path)
		}
		return nil
	}, `
		SELECT machine_id, capabilities
		FROM installations
		WHERE machine_id = ANY($1::bigint[]) AND capabilities IS NOT NULL
	`, machineIDs); err != nil {
		return fmt.Errorf("read installation repositories for reinforcement: %w", err)
	}
	if err := eachRow(ctx, querier, func(rows pgx.Rows) error {
		var machineID int64
		var key string
		if err := rows.Scan(&machineID, &key); err != nil {
			return err
		}
		appendRepo(machineID, key)
		return nil
	}, `
		SELECT machine_id, key
		FROM inventory_choices
		WHERE machine_id = ANY($1::bigint[])
		  AND lower(btrim(kind)) IN ('repository', 'depot')
		  AND lower(btrim(state)) IN ('confirmed', 'confirme')
	`, machineIDs); err != nil {
		return fmt.Errorf("read confirmed repository paths for reinforcement: %w", err)
	}
	return nil
}

func (r *CrewRepo) GetReinforcementAlert(ctx context.Context, crewID int64, seat domain.SeatKey) (*domain.ReinforcementAlert, error) {
	var alert domain.ReinforcementAlert
	var reason string
	err := QuerierFromContext(ctx, r.pool).QueryRow(ctx, `
		SELECT reason, told_at, told_session_id, last_request_id
		FROM seat_reinforcement_alerts
		WHERE crew_id = $1 AND seat_key = $2
	`, crewID, string(seat)).Scan(&reason, &alert.ToldAt, &alert.ToldSessionID, &alert.LastRequestID)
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
		INSERT INTO seat_reinforcement_alerts (crew_id, seat_key, reason, told_at, told_session_id, last_request_id)
		VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (crew_id, seat_key)
		DO UPDATE SET reason = EXCLUDED.reason, told_at = EXCLUDED.told_at,
		              told_session_id = EXCLUDED.told_session_id, last_request_id = EXCLUDED.last_request_id
	`, alert.CrewID, string(alert.Seat), string(alert.Reason), alert.ToldAt, alert.ToldSessionID, alert.LastRequestID); err != nil {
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

func (r *CrewRepo) RecordReinforcementObservation(ctx context.Context, observed domain.StructureObservation, lastRequestID int64) (bool, error) {
	recorded := false
	err := withinTxIfNeeded(ctx, r.pool, func(txCtx context.Context) error {
		querier := QuerierFromContext(txCtx, r.pool)
		var existingReason string
		var existingLast *int64
		err := querier.QueryRow(txCtx, `
			SELECT reason, last_request_id
			FROM seat_reinforcement_alerts
			WHERE crew_id = $1 AND seat_key = $2
			FOR UPDATE
		`, observed.CrewID, string(observed.AuthorSeat)).Scan(&existingReason, &existingLast)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("read reinforcement observation mark for seat %s in crew %d: %w", observed.AuthorSeat, observed.CrewID, err)
		}
		if err == nil && domain.ReinforcementReason(existingReason) == domain.ReinforcementObserved && existingLast != nil && lastRequestID <= *existingLast {
			return nil
		}
		obsRepo := StructureObservationRepo{pool: r.pool, crypto: r.crypto}
		if err := obsRepo.RecordObservations(txCtx, []domain.StructureObservation{observed}); err != nil {
			return err
		}
		if _, err := querier.Exec(txCtx, `
			INSERT INTO seat_reinforcement_alerts (crew_id, seat_key, reason, told_at, told_session_id, last_request_id)
			VALUES ($1, $2, $3, $4, NULL, $5)
			ON CONFLICT (crew_id, seat_key)
			DO UPDATE SET reason = EXCLUDED.reason, told_at = EXCLUDED.told_at,
			              told_session_id = NULL, last_request_id = EXCLUDED.last_request_id
		`, observed.CrewID, string(observed.AuthorSeat), string(domain.ReinforcementObserved), observed.At, positiveInt64Ptr(&lastRequestID)); err != nil {
			return fmt.Errorf("mark reinforcement observation for seat %s in crew %d: %w", observed.AuthorSeat, observed.CrewID, err)
		}
		recorded = true
		return nil
	})
	return recorded, err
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
		SELECT h.id, COALESCE(h.action_id, 0), h.crew_id, st.owner_user_id, h.seat_key, relay.id, h.lineage_id, h.idle_since,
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
		JOIN crews c ON c.id = h.crew_id AND c.removed_at IS NULL AND c.mode = 'block'
		JOIN structure_versions v ON v.structure_id = c.structure_id AND v.number = c.version_number AND v.validated_at IS NOT NULL
		JOIN structures st ON st.id = c.structure_id
		JOIN session_lineages l ON l.id = h.lineage_id
		JOIN sessions relay ON relay.id = l.current_session_id
		WHERE h.crew_id = $1 AND h.lineage_id IS NOT NULL AND h.seat_key IS NOT NULL
		  AND h.ended_at IS NULL AND h.stops_since IS NULL
		  AND `+autoManagedHoldSQL("h")+`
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

func (r *CrewRepo) SetReinforcementIdleSince(ctx context.Context, holdID int64, idleSince *time.Time) error {
	if _, err := QuerierFromContext(ctx, r.pool).Exec(ctx, `
		UPDATE seat_holds SET idle_since = $2 WHERE id = $1
	`, holdID, idleSince); err != nil {
		return fmt.Errorf("update idle mark of reinforcement hold %d: %w", holdID, err)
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
