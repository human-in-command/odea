package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
)

type formerSeatHold struct {
	id          int64
	ownerUserID int64
	hold        domain.SeatHold
	open        bool
}

func lastSeatHold(ctx context.Context, querier Querier, whereSQL string, id int64) (formerSeatHold, bool, error) {
	var former formerSeatHold
	var seat, launchedBy, end string
	err := querier.QueryRow(ctx, `
		SELECT h.id, st.owner_user_id, h.crew_id, COALESCE(h.seat_key, ''), COALESCE(h.launched_by_key, ''), h.lineage_id, h.action_id, h.ended_at IS NULL, COALESCE(h.end_reason, '')
		FROM seat_holds h
		JOIN crews c ON c.id = h.crew_id
		JOIN structures st ON st.id = c.structure_id
		WHERE `+whereSQL+` = $1
		ORDER BY h.ended_at IS NULL DESC, h.id DESC
		LIMIT 1
	`, id).Scan(&former.id, &former.ownerUserID, &former.hold.CrewID, &seat, &launchedBy, &former.hold.LineageID, &former.hold.ActionID, &former.open, &end)
	if errors.Is(err, pgx.ErrNoRows) {
		return formerSeatHold{}, false, nil
	}
	if err != nil {
		return formerSeatHold{}, false, fmt.Errorf("read the last place of %s %d: %w", whereSQL, id, err)
	}
	former.hold.Seat, former.hold.LaunchedBy, former.hold.End = domain.SeatKey(seat), domain.SeatKey(launchedBy), domain.SeatHoldEnd(end)
	return former, true, nil
}

func (r *OrchestrationRepo) SeatLaunchedSession(ctx context.Context, actionID, sessionID int64, now time.Time) (domain.SeatArrival, error) {
	var arrival domain.SeatArrival
	err := withinTxIfNeeded(ctx, r.pool, func(txCtx context.Context) error {
		querier := QuerierFromContext(txCtx, r.pool)
		reserved, found, err := lastSeatHold(txCtx, querier, "h.action_id", actionID)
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
		arrival.SeatName, held, err = returnToSeat(txCtx, querier, r.crypto, reserved, reserved.hold.End == domain.SeatHoldLaunchFailed)
		arrival.Lost = !held && reserved.hold.Seat != ""
		if err != nil {
			return err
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

func returnLineageToSeat(ctx context.Context, querier Querier, crypto contentCrypto, sessionID int64, now time.Time) error {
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
	if err != nil || !found || former.open || !slices.Contains(domain.SeatHoldEndsGivingBack(), former.hold.End) {
		return err
	}
	former.hold.ActionID, former.hold.StartedAt = nil, now
	_, _, err = returnToSeat(ctx, querier, crypto, former, true)
	return err
}

func returnToSeat(ctx context.Context, querier Querier, crypto contentCrypto, former formerSeatHold, allowed bool) (string, bool, error) {
	if err := lockOwnedCrew(ctx, querier, former.ownerUserID, former.hold.CrewID); err != nil {
		return "", false, err
	}
	if former.hold.Seat == "" {
		return returnUnplanned(ctx, querier, former, allowed)
	}
	seat, planned, taken, err := readCrewSeat(ctx, querier, crypto, former.ownerUserID, former.hold.CrewID, former.hold.Seat)
	if err != nil {
		return "", false, err
	}
	if !planned {
		return string(former.hold.Seat), false, nil
	}
	if !allowed || !seat.HeldBy.HasRoom(taken) {
		return seat.Name, false, nil
	}
	_, err = insertSeatHold(ctx, querier, former.hold)
	if errors.Is(err, domain.ErrConflict) {
		return seat.Name, false, nil
	}
	return seat.Name, err == nil, err
}

func readCrewSeat(ctx context.Context, querier Querier, crypto contentCrypto, ownerUserID, crewID int64, key domain.SeatKey) (domain.Seat, bool, int, error) {
	var stored string
	var keyID *string
	var taken int
	if err := querier.QueryRow(ctx, `
		SELECT v.plan, v.content_key_id,
		       (SELECT count(*) FROM seat_holds h WHERE h.crew_id = c.id AND h.seat_key = $2 AND h.ended_at IS NULL)
		FROM crews c
		JOIN structure_versions v ON v.structure_id = c.structure_id AND v.number = c.version_number
		WHERE c.id = $1
	`, crewID, string(key)).Scan(&stored, &keyID, &taken); err != nil {
		return domain.Seat{}, false, 0, fmt.Errorf("read the plan of crew %d: %w", crewID, err)
	}
	opened, err := crypto.readContentText(domain.OwnerContentScope("structure_versions", "plan", ownerUserID), keyID, stored)
	if err != nil {
		return domain.Seat{}, false, 0, fmt.Errorf("open the plan of crew %d: %w", crewID, err)
	}
	var plan domain.StructurePlan
	if err := json.Unmarshal([]byte(opened), &plan); err != nil {
		return domain.Seat{}, false, 0, fmt.Errorf("decode the plan of crew %d: %w", crewID, err)
	}
	seat, planned := plan.SeatOf(key)
	return seat, planned, taken, nil
}

func (r *OrchestrationRepo) RepeatSeatReservation(ctx context.Context, failedActionID, nextActionID int64, now time.Time) error {
	ends := []string{string(domain.SeatHoldLaunchFailed)}
	for _, end := range domain.SeatHoldEndsGivingBack() {
		ends = append(ends, string(end))
	}
	if _, err := QuerierFromContext(ctx, r.pool).Exec(ctx, `
		INSERT INTO seat_holds (crew_id, seat_key, launched_by_key, action_id, started_at)
		SELECT former.crew_id, former.seat_key, former.launched_by_key, $2::bigint, $3::timestamptz
		FROM (SELECT crew_id, seat_key, launched_by_key, ended_at, end_reason FROM seat_holds WHERE action_id = $1 ORDER BY id DESC LIMIT 1) former
		WHERE former.ended_at IS NULL OR former.end_reason = ANY($4::text[])
		ON CONFLICT DO NOTHING
	`, failedActionID, nextActionID, now, ends); err != nil {
		return fmt.Errorf("keep the place of launch %d for launch %d: %w", failedActionID, nextActionID, err)
	}
	return nil
}

func (r *OrchestrationRepo) SignalCurrentRelay(ctx context.Context, sessionID int64, line string, now time.Time) error {
	querier := QuerierFromContext(ctx, r.pool)
	var relayID, agentID int64
	err := querier.QueryRow(ctx, `
		SELECT relay.id, relay.agent_id
		FROM sessions s
		LEFT JOIN session_lineages l ON l.id = s.lineage_id
		JOIN sessions relay ON relay.id = COALESCE(l.current_session_id, s.id)
		WHERE s.id = $1 AND relay.ended_at IS NULL
	`, sessionID).Scan(&relayID, &agentID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("find the current relay of session %d: %w", sessionID, err)
	}
	sealed, keyID, err := r.crypto.sealBreadcrumbLine(ctx, querier, agentID, nil, line)
	if err != nil {
		return fmt.Errorf("seal a signal for session %d: %w", relayID, err)
	}
	if _, err := querier.Exec(ctx, `
		INSERT INTO breadcrumbs (to_agent, to_session, kind, line, created_at, content_key_id)
		VALUES ($1, $2, 'signal', $3, $4, $5)
	`, agentID, relayID, sealed, now, keyID); err != nil {
		return fmt.Errorf("signal session %d: %w", relayID, err)
	}
	return nil
}
