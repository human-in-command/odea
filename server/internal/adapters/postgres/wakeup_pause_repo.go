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
	messagingports "odea/server/internal/ports/messaging"
)

var _ messagingports.WakeupPauseRepository = (*MessagingRepo)(nil)

type wakeupCrewMatch struct {
	crewID      int64
	ownerUserID int64
	rawPlan     string
	keyID       *string
	planObject  string
	planKey     string
	targetSeat  domain.SeatKey
}

func (r *MessagingRepo) ReadWakeupPauseContext(
	ctx context.Context,
	threadID int64,
	wakeupNumber int,
	actorUserID int64,
	callerSessionID *int64,
) (messagingports.WakeupPauseContext, error) {
	querier := QuerierFromContext(ctx, r.pool)
	var out messagingports.WakeupPauseContext

	if callerSessionID != nil && *callerSessionID > 0 {
		crewRepo := &CrewRepo{pool: r.pool, crypto: r.crypto}
		caller, err := crewRepo.GetStructureCaller(ctx, actorUserID, *callerSessionID)
		if err != nil && !errors.Is(err, domain.ErrNotFound) {
			return out, err
		}
		out.Caller = caller
	}

	var pausedAt *time.Time
	var pausedBySeat string
	var targetCrewID, targetLineageID *int64
	var chosenSeats []string
	err := querier.QueryRow(ctx, `
		SELECT paused_at, COALESCE(paused_by_seat, ''), target_crew_id, target_seats, target_lineage_id
		FROM wakeups
		WHERE thread_id = $1 AND number = $2
		FOR UPDATE
	`, threadID, wakeupNumber).Scan(&pausedAt, &pausedBySeat, &targetCrewID, &chosenSeats, &targetLineageID)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return out, fmt.Errorf("read wakeup (%d, %d) pause state: %w", threadID, wakeupNumber, err)
	}
	if err == nil {
		out.WakeupPaused = pausedAt != nil
		out.WakeupPausedBySeat = domain.SeatKey(pausedBySeat)
	}

	var (
		match         wakeupCrewMatch
		commonOwnerID int64
		hasCrew       bool
		found         bool
	)
	switch {
	case targetLineageID != nil:
		match, found, err = findLineageCrewMatch(ctx, querier, *targetLineageID)
		hasCrew = found
	case targetCrewID != nil:
		match, found, err = findActiveCrewMatch(ctx, querier, *targetCrewID)
		hasCrew = found
	default:
		match, commonOwnerID, hasCrew, found, err = findWakeupCrewMatch(ctx, querier, threadID, wakeupNumber)
	}
	if err != nil {
		return out, err
	}
	out.ThreadHasCrew = hasCrew
	if !found {
		out.OwnerUserID = commonOwnerID
		return out, nil
	}

	opened, err := r.crypto.readContentText(domain.OwnerContentScope("structure_versions", "plan", match.ownerUserID), match.keyID, match.rawPlan)
	if err != nil {
		return out, fmt.Errorf("open plan of crew %d: %w", match.crewID, err)
	}
	if err := json.Unmarshal([]byte(opened), &out.Plan); err != nil {
		return out, fmt.Errorf("decode plan of crew %d: %w", match.crewID, err)
	}
	out.OwnerUserID = match.ownerUserID
	out.ThreadCrewID = match.crewID

	if targetCrewID != nil {
		slices.Sort(chosenSeats)
		out.TargetSeats = seatKeysFromText(chosenSeats)
		return out, nil
	}
	if targetLineageID != nil {
		out.TargetSeats = []domain.SeatKey{match.targetSeat}
		return out, nil
	}
	targetSeats, err := readWakeupTargetSeats(ctx, querier, threadID, match.crewID, out.Plan, match.planObject, match.planKey)
	if err != nil {
		return out, err
	}
	out.TargetSeats = targetSeats
	return out, nil
}

func findLineageCrewMatch(ctx context.Context, querier Querier, lineageID int64) (wakeupCrewMatch, bool, error) {
	var match wakeupCrewMatch
	var seatKey string
	err := querier.QueryRow(ctx, `
		SELECT c.id, st.owner_user_id, v.plan, v.content_key_id, sh.seat_key
		FROM seat_holds sh
		JOIN crews c ON c.id = sh.crew_id AND c.removed_at IS NULL
		JOIN structures st ON st.id = c.structure_id
		JOIN structure_versions v ON v.structure_id = c.structure_id AND v.number = c.version_number
		WHERE sh.lineage_id = $1 AND sh.ended_at IS NULL AND sh.seat_key IS NOT NULL
	`, lineageID).Scan(&match.crewID, &match.ownerUserID, &match.rawPlan, &match.keyID, &seatKey)
	if errors.Is(err, pgx.ErrNoRows) {
		return wakeupCrewMatch{}, false, nil
	}
	if err != nil {
		return wakeupCrewMatch{}, false, fmt.Errorf("read crew of lineage %d: %w", lineageID, err)
	}
	match.targetSeat = domain.SeatKey(seatKey)
	return match, true, nil
}

func findActiveCrewMatch(ctx context.Context, querier Querier, crewID int64) (wakeupCrewMatch, bool, error) {
	var match wakeupCrewMatch
	err := querier.QueryRow(ctx, `
		SELECT c.id, st.owner_user_id, v.plan, v.content_key_id
		FROM crews c
		JOIN structures st ON st.id = c.structure_id
		JOIN structure_versions v ON v.structure_id = c.structure_id AND v.number = c.version_number
		WHERE c.id = $1 AND c.removed_at IS NULL
	`, crewID).Scan(&match.crewID, &match.ownerUserID, &match.rawPlan, &match.keyID)
	if errors.Is(err, pgx.ErrNoRows) {
		return wakeupCrewMatch{}, false, nil
	}
	if err != nil {
		return wakeupCrewMatch{}, false, fmt.Errorf("read active crew %d: %w", crewID, err)
	}
	return match, true, nil
}

func findWakeupCrewMatch(ctx context.Context, querier Querier, threadID int64, wakeupNumber int) (wakeupCrewMatch, int64, bool, bool, error) {
	var match wakeupCrewMatch
	err := querier.QueryRow(ctx, `
		SELECT c.id, st.owner_user_id, v.plan, v.content_key_id, COALESCE(cw.plan_object, ''), COALESCE(cw.plan_key, '')
		FROM wakeups w
		JOIN crew_wakeups cw ON cw.wakeup_id = w.id
		JOIN crews c ON c.id = cw.crew_id AND c.removed_at IS NULL
		JOIN structures st ON st.id = c.structure_id
		JOIN structure_versions v ON v.structure_id = c.structure_id AND v.number = c.version_number
		WHERE w.thread_id = $1 AND w.number = $2
	`, threadID, wakeupNumber).Scan(&match.crewID, &match.ownerUserID, &match.rawPlan, &match.keyID, &match.planObject, &match.planKey)
	if err == nil {
		return match, match.ownerUserID, true, true, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return wakeupCrewMatch{}, 0, false, false, fmt.Errorf("read crew wakeup (%d, %d): %w", threadID, wakeupNumber, err)
	}

	err = querier.QueryRow(ctx, `
		SELECT c.id, st.owner_user_id, v.plan, v.content_key_id, ct.plan_object, ct.plan_key
		FROM crew_threads ct
		JOIN crews c ON c.id = ct.crew_id AND c.removed_at IS NULL
		JOIN structures st ON st.id = c.structure_id
		JOIN structure_versions v ON v.structure_id = c.structure_id AND v.number = c.version_number
		WHERE ct.thread_id = $1 AND ct.left_plan_at IS NULL
	`, threadID).Scan(&match.crewID, &match.ownerUserID, &match.rawPlan, &match.keyID, &match.planObject, &match.planKey)
	if err == nil {
		return match, match.ownerUserID, true, true, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return wakeupCrewMatch{}, 0, false, false, fmt.Errorf("read crew thread %d: %w", threadID, err)
	}

	var matches []wakeupCrewMatch
	if err := eachRow(ctx, querier, func(rows pgx.Rows) error {
		var row wakeupCrewMatch
		if err := rows.Scan(&row.crewID, &row.ownerUserID, &row.rawPlan, &row.keyID); err != nil {
			return err
		}
		matches = append(matches, row)
		return nil
	}, `
		SELECT DISTINCT c.id, st.owner_user_id, v.plan, v.content_key_id
		FROM crews c
		JOIN structures st ON st.id = c.structure_id
		JOIN structure_versions v ON v.structure_id = c.structure_id AND v.number = c.version_number
		WHERE c.removed_at IS NULL
		  AND (
			EXISTS (
				SELECT 1 FROM thread_participants tp
				JOIN sessions s ON s.id = tp.session_id
				JOIN seat_holds sh ON sh.lineage_id = s.lineage_id
				WHERE tp.thread_id = $1 AND sh.crew_id = c.id AND sh.ended_at IS NULL
				  AND (
				      s.ended_at IS NULL
				      OR EXISTS (
				          SELECT 1 FROM handoffs h
				          WHERE h.session_id = s.id
				            AND `+handoffAwaitsSuccessorSQL("h")+`
				      )
				  )
			)
			OR EXISTS (
				SELECT 1 FROM wakeups w
				JOIN sessions s ON s.id = w.set_by_session
				JOIN seat_holds sh ON sh.lineage_id = s.lineage_id
				WHERE w.thread_id = $1 AND w.number = $2 AND sh.crew_id = c.id AND sh.ended_at IS NULL
			)
		  )
		ORDER BY c.id ASC
	`, threadID, wakeupNumber); err != nil {
		return wakeupCrewMatch{}, 0, false, false, fmt.Errorf("read crews for wakeup (%d, %d): %w", threadID, wakeupNumber, err)
	}
	if len(matches) == 0 {
		return wakeupCrewMatch{}, 0, false, false, nil
	}
	if len(matches) == 1 {
		return matches[0], matches[0].ownerUserID, true, true, nil
	}
	commonOwner := matches[0].ownerUserID
	for _, row := range matches[1:] {
		if row.ownerUserID != commonOwner {
			return wakeupCrewMatch{}, 0, true, false, nil
		}
	}
	return wakeupCrewMatch{}, commonOwner, true, false, nil
}

func readWakeupTargetSeats(
	ctx context.Context,
	querier Querier,
	threadID, crewID int64,
	plan domain.StructurePlan,
	planObject, planKey string,
) ([]domain.SeatKey, error) {
	var seats []domain.SeatKey
	addSeat := func(seat domain.SeatKey) {
		if seat != "" && !slices.Contains(seats, seat) {
			seats = append(seats, seat)
		}
	}
	if err := eachRow(ctx, querier, func(rows pgx.Rows) error {
		var seat string
		if err := rows.Scan(&seat); err != nil {
			return err
		}
		addSeat(domain.SeatKey(seat))
		return nil
	}, `
		SELECT DISTINCT sh.seat_key
		FROM thread_participants tp
		JOIN agents a ON a.id = tp.agent_id
		JOIN sessions s ON s.id = tp.session_id
		JOIN seat_holds sh ON sh.lineage_id = s.lineage_id AND sh.crew_id = $2 AND sh.ended_at IS NULL
		WHERE tp.thread_id = $1
		  AND a.agent_type <> 'human'
		  AND sh.seat_key IS NOT NULL
		  AND (
		      s.ended_at IS NULL
		      OR EXISTS (
		          SELECT 1 FROM handoffs h
		          WHERE h.session_id = s.id
		            AND `+handoffAwaitsSuccessorSQL("h")+`
		      )
		  )
		ORDER BY 1
	`, threadID, crewID); err != nil {
		return nil, fmt.Errorf("read target seats for thread %d crew %d: %w", threadID, crewID, err)
	}
	switch planObject {
	case "seat":
		addSeat(domain.SeatKey(planKey))
	case "thread":
		for _, planned := range plan.Threads {
			if string(planned.Key) != planKey {
				continue
			}
			for _, participant := range planned.Participants {
				if participant.Party == domain.PlanPartySeat && participant.Entry == domain.PlanParticipantPresent {
					addSeat(participant.Seat)
				}
			}
		}
	}
	slices.Sort(seats)
	return seats, nil
}

func (r *MessagingRepo) PauseWakeup(ctx context.Context, threadID int64, number int, bySeat domain.SeatKey, now time.Time) (domain.Wakeup, error) {
	querier := QuerierFromContext(ctx, r.pool)
	var id int64
	var state string
	err := querier.QueryRow(ctx, `
		SELECT id, state FROM wakeups WHERE thread_id = $1 AND number = $2 FOR UPDATE
	`, threadID, number).Scan(&id, &state)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Wakeup{}, domain.ErrNotFound
	}
	if err != nil {
		return domain.Wakeup{}, fmt.Errorf("lock wakeup (%d, %d) for pause: %w", threadID, number, err)
	}
	if state != string(domain.WakeupStateActive) {
		return domain.Wakeup{}, domain.ErrConflict
	}
	if bySeat == "" {
		if _, err := querier.Exec(ctx, `
			UPDATE wakeups
			SET paused_at = COALESCE(paused_at, $2),
			    paused_by_seat = NULL
			WHERE id = $1 AND state = 'active'
		`, id, now.UTC()); err != nil {
			return domain.Wakeup{}, fmt.Errorf("pause wakeup (%d, %d): %w", threadID, number, err)
		}
	} else {
		seatText := string(bySeat)
		if _, err := querier.Exec(ctx, `
			UPDATE wakeups
			SET paused_at = $2,
			    paused_by_seat = $3
			WHERE id = $1 AND state = 'active' AND paused_at IS NULL
		`, id, now.UTC(), seatText); err != nil {
			return domain.Wakeup{}, fmt.Errorf("pause wakeup (%d, %d): %w", threadID, number, err)
		}
	}
	return r.scanWakeup(querier.QueryRow(ctx, wakeupSelect+` WHERE wk.id = $1`, id))
}

func (r *MessagingRepo) ResumeWakeup(
	ctx context.Context,
	threadID int64,
	number int,
	now time.Time,
	loc *time.Location,
) (domain.Wakeup, *domain.MissedWakeupNotice, error) {
	querier := QuerierFromContext(ctx, r.pool)
	var (
		item         domain.PausedWakeup
		state        string
		pausedAt     *time.Time
		nextFireAt   *time.Time
		stillBlocked bool
		threadOpen   bool
	)
	err := querier.QueryRow(ctx, `
		SELECT w.id, w.state, w.paused_at, w.first_fire_at, w.interval_seconds, COALESCE(w.days, ''), w.ends_at, w.next_fire_at,
		       t.state = 'open',
		       (COALESCE(u.wakeups_paused, FALSE) OR `+wakeupBlockedByPausedCrewSQL("w")+`)
		FROM wakeups w
		JOIN threads t ON t.id = w.thread_id
		LEFT JOIN agents a ON a.id = w.set_by_agent
		LEFT JOIN machines m ON m.id = a.machine_id
		LEFT JOIN users u ON u.id = `+wakeupOwnerUserIDSQL+`
		WHERE w.thread_id = $1 AND w.number = $2
		FOR UPDATE OF w
	`, threadID, number).Scan(&item.ID, &state, &pausedAt, &item.FirstFireAt, &item.IntervalSeconds, &item.Days, &item.EndsAt, &nextFireAt, &threadOpen, &stillBlocked)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Wakeup{}, nil, domain.ErrNotFound
	}
	if err != nil {
		return domain.Wakeup{}, nil, fmt.Errorf("lock wakeup (%d, %d) for resume: %w", threadID, number, err)
	}
	if state != string(domain.WakeupStateActive) {
		return domain.Wakeup{}, nil, domain.ErrConflict
	}
	var notice *domain.MissedWakeupNotice
	if pausedAt != nil {
		if _, err := querier.Exec(ctx, `
			UPDATE wakeups SET paused_at = NULL, paused_by_seat = NULL WHERE id = $1 AND state = 'active'
		`, item.ID); err != nil {
			return domain.Wakeup{}, nil, fmt.Errorf("resume wakeup (%d, %d): %w", threadID, number, err)
		}
		if threadOpen && !stillBlocked && nextFireAt != nil && !nextFireAt.UTC().After(now.UTC()) {
			item.NextFireAt = nextFireAt.UTC()
			actions := domain.PlanPausedWakeupsResume([]domain.PausedWakeup{item}, now.UTC(), loc)
			notices, err := applyPausedWakeupResumeActionsTx(ctx, querier, r.crypto, actions, now.UTC())
			if err != nil {
				return domain.Wakeup{}, nil, err
			}
			if len(notices) > 0 {
				reported := notices[0]
				notice = &reported
			}
		}
	}
	resumed, err := r.scanWakeup(querier.QueryRow(ctx, wakeupSelect+` WHERE wk.id = $1`, item.ID))
	return resumed, notice, err
}
