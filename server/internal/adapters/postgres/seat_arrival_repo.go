package postgres

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"odea/server/internal/domain"
)

type formerSeatHold struct {
	id          int64
	ownerUserID int64
	hold        domain.SeatHold
	endedAt     *time.Time
}

func lastSeatHold(ctx context.Context, querier Querier, whereSQL string, id int64) (formerSeatHold, bool, error) {
	var former formerSeatHold
	var seat, countsFor, end string
	err := querier.QueryRow(ctx, `
		SELECT h.id, st.owner_user_id, h.crew_id, COALESCE(h.seat_key, ''), COALESCE(h.counts_for_key, ''), h.lineage_id, h.action_id, h.ended_at, COALESCE(h.end_reason, '')
		FROM seat_holds h
		JOIN crews c ON c.id = h.crew_id
		JOIN structures st ON st.id = c.structure_id
		WHERE `+whereSQL+` = $1
		ORDER BY h.ended_at IS NULL DESC, h.ended_at DESC, h.id DESC
		LIMIT 1
	`, id).Scan(&former.id, &former.ownerUserID, &former.hold.CrewID, &seat, &countsFor, &former.hold.LineageID, &former.hold.ActionID, &former.endedAt, &end)
	if errors.Is(err, pgx.ErrNoRows) {
		return formerSeatHold{}, false, nil
	}
	if err != nil {
		return formerSeatHold{}, false, fmt.Errorf("read the last place of %s %d: %w", whereSQL, id, err)
	}
	former.hold.Seat, former.hold.CountsFor, former.hold.End = domain.SeatKey(seat), domain.SeatKey(countsFor), domain.SeatHoldEnd(end)
	return former, true, nil
}

func (r *OrchestrationRepo) SeatLaunchedSession(ctx context.Context, actionID, sessionID int64, now time.Time) (domain.SeatArrival, error) {
	var arrival domain.SeatArrival
	err := withinTxIfNeeded(ctx, r.pool, func(txCtx context.Context) error {
		querier := QuerierFromContext(txCtx, r.pool)
		reserved, found, err := reservationOfLaunch(txCtx, querier, actionID, now)
		if err != nil || !found || reserved.hold.LineageID != nil {
			return err
		}
		lineageID, err := lockSeatHolderLineage(txCtx, querier, reserved.ownerUserID, sessionID)
		if errors.Is(err, domain.ErrNotFound) || errors.Is(err, domain.ErrSeatForLiaison) {
			return nil
		}
		if err != nil {
			return err
		}
		held, err := fillSeatReservation(txCtx, querier, reserved.id, lineageID, now)
		if err != nil || held {
			return err
		}
		reserved.hold.LineageID, reserved.hold.StartedAt = &lineageID, now
		arrival.SeatName, held, err = returnToSeat(txCtx, r.pool, querier, r.crypto, reserved, sessionID, reserved.hold.ActionID, reserved.hold.ActionID, reserved.hold.End == domain.SeatHoldLaunchFailed)
		if err != nil {
			return err
		}
		if !held && reserved.hold.Seat != "" {
			if arrival.Lost, err = holdsNoSeat(txCtx, querier, lineageID); err != nil {
				return err
			}
		}
		if _, err := querier.Exec(txCtx, `
			UPDATE seat_holds SET lineage_id = $2 WHERE id = $1 AND lineage_id IS NULL
		`, reserved.id, lineageID); err != nil {
			return fmt.Errorf("record who came for seat hold %d: %w", reserved.id, err)
		}
		return nil
	})
	return arrival, err
}

func reservationOfLaunch(ctx context.Context, querier Querier, actionID int64, now time.Time) (formerSeatHold, bool, error) {
	reserved, found, err := lastSeatHold(ctx, querier, "h.action_id", actionID)
	if err != nil || found {
		return reserved, found, err
	}
	if err := reserveForLateRelief(ctx, querier, actionID, now); err != nil {
		return formerSeatHold{}, false, err
	}
	return lastSeatHold(ctx, querier, "h.action_id", actionID)
}

func fillSeatReservation(ctx context.Context, querier Querier, holdID, lineageID int64, now time.Time) (bool, error) {
	tag, err := querier.Exec(ctx, `
		UPDATE seat_holds h
		SET lineage_id = $2,
		    ended_at = CASE WHEN seated.already THEN $3::timestamptz END,
		    end_reason = CASE WHEN seated.already THEN $4::text END
		FROM (SELECT EXISTS (SELECT 1 FROM seat_holds o WHERE o.lineage_id = $2 AND o.ended_at IS NULL) AS already) seated
		WHERE h.id = $1 AND h.lineage_id IS NULL AND h.ended_at IS NULL
	`, holdID, lineageID, now, string(domain.SeatHoldMerged))
	if err != nil {
		return false, fmt.Errorf("fill seat hold %d: %w", holdID, err)
	}
	return tag.RowsAffected() > 0, nil
}

func returnLineageToSeat(ctx context.Context, pool *pgxpool.Pool, querier Querier, crypto contentCrypto, sessionID int64, now time.Time) error {
	var lineageID *int64
	if err := querier.QueryRow(ctx, `
		SELECT (SELECT l.id FROM session_lineages l WHERE l.id = s.lineage_id AND l.current_session_id = s.id)
		FROM sessions s WHERE s.id = $1 AND s.ended_at IS NULL AND NOT `+liaisonSessionSQL("s.id")+`
	`, sessionID).Scan(&lineageID); err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("read the lineage of session %d: %w", sessionID, err)
	}
	if lineageID == nil {
		return nil
	}
	former, found, err := lastSeatHold(ctx, querier, "h.lineage_id", *lineageID)
	if err != nil || !found || former.endedAt == nil || !slices.Contains(domain.SeatHoldEndsGivingBack(), former.hold.End) {
		return err
	}
	originActionID := former.hold.ActionID
	former.hold.ActionID, former.hold.StartedAt = nil, now
	seatName, held, err := returnToSeat(ctx, pool, querier, crypto, former, sessionID, nil, originActionID, true)
	if err != nil || held || former.hold.Seat == "" {
		return err
	}
	return tellPlaceIsGone(ctx, querier, crypto, sessionID, *lineageID, *former.endedAt, domain.SeatArrival{SeatName: seatName, Lost: true}, now)
}

func returnToSeat(ctx context.Context, pool *pgxpool.Pool, querier Querier, crypto contentCrypto, former formerSeatHold, sessionID int64, ownActionID, originActionID *int64, allowed bool) (string, bool, error) {
	if err := lockOwnedCrew(ctx, querier, former.ownerUserID, former.hold.CrewID); err != nil {
		return "", false, err
	}
	observations := StructureObservationRepo{pool: pool, crypto: crypto, levels: NewOrchestrationRepo(pool)}
	work, isWorking, err := observations.ReadCrewWork(ctx, former.hold.CrewID, domain.AskedGesture{})
	if err != nil {
		return "", false, err
	}
	if !isWorking {
		return string(former.hold.Seat), false, nil
	}
	seatName := ""
	if former.hold.Seat != "" {
		seat, planned := work.Situation.Plan.SeatOf(former.hold.Seat)
		if !planned {
			return string(former.hold.Seat), false, nil
		}
		seatName = seat.Name
	}
	if !allowed || !work.Situation.HasFreePlace(former.hold.Seat, former.hold.CountsFor) {
		return seatName, false, nil
	}
	if work.Mode == domain.CrewBlocks {
		admitted, err := admitsReturningSession(ctx, pool, querier, work, former, sessionID, ownActionID, originActionID)
		if err != nil || !admitted {
			return seatName, false, err
		}
	}
	if former.hold.Seat == "" {
		return returnUnplanned(ctx, querier, former, true)
	}
	_, err = insertSeatHold(ctx, querier, former.hold)
	if errors.Is(err, domain.ErrConflict) {
		return seatName, false, nil
	}
	return seatName, err == nil, err
}

func admitsReturningSession(ctx context.Context, pool *pgxpool.Pool, querier Querier, work domain.CrewWork, former formerSeatHold, sessionID int64, ownActionID, originActionID *int64) (bool, error) {
	choices, err := NewOrchestrationRepo(pool).ListUserLevelModelChoices(ctx, work.Situation.Owner)
	if err != nil {
		return false, err
	}
	var run, launcher crewSessionRun
	if err := querier.QueryRow(ctx, `
		SELECT COALESCE(holder.agent_type, ''), COALESCE(s.model, ''), COALESCE(s.reasoning, ''), `+replayKeysSQL("spawn.parameters", replayLaunchKeys)+`,
		       COALESCE(launching.agent_type, ''), COALESCE(launcher.model, ''), COALESCE(launcher.reasoning, ''), `+replayKeysSQL("launcher_spawn.parameters", replayLaunchKeys)+`
		FROM sessions s
		JOIN agents holder ON holder.id = s.agent_id
		LEFT JOIN LATERAL (
			SELECT earliest.spawn_action_id
			FROM sessions earliest
			WHERE earliest.lineage_id = s.lineage_id AND earliest.spawn_action_id IS NOT NULL
			ORDER BY earliest.started_at, earliest.id
			LIMIT 1
		) origin ON TRUE
		LEFT JOIN actions spawn ON spawn.id = COALESCE(s.spawn_action_id, $2)
		LEFT JOIN actions first_spawn ON first_spawn.id = COALESCE(origin.spawn_action_id, $3)
		LEFT JOIN sessions launcher ON launcher.id = first_spawn.requester_session_id
		LEFT JOIN agents launching ON launching.id = launcher.agent_id
		LEFT JOIN actions launcher_spawn ON launcher_spawn.id = launcher.spawn_action_id
		WHERE s.id = $1
	`, sessionID, ownActionID, originActionID).Scan(
		&run.tool, &run.model, &run.reasoning, &run.parameters,
		&launcher.tool, &launcher.model, &launcher.reasoning, &launcher.parameters,
	); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return false, nil
		}
		return false, fmt.Errorf("read the level of returning session %d: %w", sessionID, err)
	}
	level, err := run.level(choices)
	if err != nil {
		return false, err
	}
	var ceiling domain.CognitiveLevel
	if former.hold.Seat == "" {
		if ceiling, err = launcher.level(choices); err != nil {
			return false, err
		}
	}
	return work.AdmitsReturn(former.hold.Seat, former.hold.CountsFor, level, ceiling), nil
}

func readCrewSeat(ctx context.Context, querier Querier, crypto contentCrypto, ownerUserID, crewID int64, key domain.SeatKey) (domain.Seat, bool, error) {
	plan, found, err := readCrewPlan(ctx, querier, crypto, ownerUserID, crewID)
	if err != nil || !found {
		return domain.Seat{}, false, err
	}
	seat, planned := plan.SeatOf(key)
	return seat, planned, nil
}

func readCrewPlan(ctx context.Context, querier Querier, crypto contentCrypto, ownerUserID, crewID int64) (domain.StructurePlan, bool, error) {
	var stored string
	var keyID *string
	var plan domain.StructurePlan
	if err := querier.QueryRow(ctx, `
		SELECT v.plan, v.content_key_id
		FROM crews c
		JOIN structure_versions v ON v.structure_id = c.structure_id AND v.number = c.version_number
		WHERE c.id = $1 AND c.removed_at IS NULL
	`, crewID).Scan(&stored, &keyID); errors.Is(err, pgx.ErrNoRows) {
		return plan, false, nil
	} else if err != nil {
		return plan, false, fmt.Errorf("read the plan of crew %d: %w", crewID, err)
	}
	opened, err := crypto.readContentText(domain.OwnerContentScope("structure_versions", "plan", ownerUserID), keyID, stored)
	if err != nil {
		return plan, false, fmt.Errorf("open the plan of crew %d: %w", crewID, err)
	}
	if err := json.Unmarshal([]byte(opened), &plan); err != nil {
		return plan, false, fmt.Errorf("decode the plan of crew %d: %w", crewID, err)
	}
	return plan, true, nil
}

func (r *OrchestrationRepo) RepeatSeatReservation(ctx context.Context, failedActionID, nextActionID int64, now time.Time) error {
	querier := QuerierFromContext(ctx, r.pool)
	former, found, err := lastSeatHold(ctx, querier, "h.action_id", failedActionID)
	if err != nil || !found {
		return err
	}
	_, planned, err := readCrewSeat(ctx, querier, r.crypto, former.ownerUserID, former.hold.CrewID, cmp.Or(former.hold.Seat, former.hold.CountsFor))
	if err != nil || !planned {
		return err
	}
	ends := append(seatHoldEndsGivingBack(), string(domain.SeatHoldLaunchFailed))
	if _, err := querier.Exec(ctx, `
		INSERT INTO seat_holds (crew_id, seat_key, counts_for_key, action_id, started_at)
		SELECT former.crew_id, former.seat_key, former.counts_for_key, $2::bigint, $3::timestamptz
		FROM (SELECT crew_id, seat_key, counts_for_key, ended_at, end_reason FROM seat_holds WHERE action_id = $1 ORDER BY id DESC LIMIT 1) former
		WHERE former.ended_at IS NULL OR former.end_reason = ANY($4::text[])
		ON CONFLICT DO NOTHING
	`, failedActionID, nextActionID, now, ends); err != nil {
		return fmt.Errorf("keep the place of launch %d for launch %d: %w", failedActionID, nextActionID, err)
	}
	if _, err := querier.Exec(ctx, `
		INSERT INTO crew_launches (action_id, crew_id, structure_id, version_number, plan_object, plan_key, plan_constraint, calling_request_id)
		SELECT $2::bigint, crew_id, structure_id, version_number, plan_object, plan_key, plan_constraint, calling_request_id
		FROM crew_launches
		WHERE action_id = $1
		ON CONFLICT (action_id) DO NOTHING
	`, failedActionID, nextActionID); err != nil {
		return fmt.Errorf("keep the structure origin of launch %d for launch %d: %w", failedActionID, nextActionID, err)
	}
	return nil
}
