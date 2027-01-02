package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
	structuresports "odea/server/internal/ports/structures"
)

var _ structuresports.CrewPauseRepository = (*CrewRepo)(nil)

func readCrewAbsences(ctx context.Context, querier Querier, crewID int64) ([]domain.CrewAbsence, error) {
	var absences []domain.CrewAbsence
	if err := eachRow(ctx, querier, func(rows pgx.Rows) error {
		var absence domain.CrewAbsence
		var seat string
		if err := rows.Scan(&seat, &absence.AbsentSince, &absence.PauseLifted, &absence.LiftedAt, &absence.AlertedAt); err != nil {
			return err
		}
		absence.Seat = domain.SeatKey(seat)
		absences = append(absences, absence)
		return nil
	}, `
		SELECT seat_key, absent_since, pause_lifted, lifted_at, alerted_at
		FROM crew_seat_absences
		WHERE crew_id = $1
		ORDER BY seat_key
	`, crewID); err != nil {
		return nil, fmt.Errorf("read seat absences of crew %d: %w", crewID, err)
	}
	return absences, nil
}

func attachCrewAbsences(ctx context.Context, querier Querier, crews []domain.CrewAtWork) error {
	if len(crews) == 0 {
		return nil
	}
	ids := make([]int64, len(crews))
	byID := make(map[int64]int, len(crews))
	for i, crew := range crews {
		ids[i] = crew.ID
		byID[crew.ID] = i
	}
	return eachRow(ctx, querier, func(rows pgx.Rows) error {
		var crewID int64
		var seat string
		var absence domain.CrewAbsence
		if err := rows.Scan(&crewID, &seat, &absence.AbsentSince, &absence.PauseLifted, &absence.LiftedAt, &absence.AlertedAt); err != nil {
			return err
		}
		absence.Seat = domain.SeatKey(seat)
		if idx, ok := byID[crewID]; ok {
			crews[idx].Absences = append(crews[idx].Absences, absence)
		}
		return nil
	}, `
		SELECT crew_id, seat_key, absent_since, pause_lifted, lifted_at, alerted_at
		FROM crew_seat_absences
		WHERE crew_id = ANY($1::bigint[])
		ORDER BY crew_id, seat_key
	`, ids)
}

func (r *CrewRepo) SetCrewManualPause(ctx context.Context, crewID int64, pausedAt *time.Time, bySeat domain.SeatKey) error {
	var seatPtr *string
	if pausedAt != nil && bySeat != "" {
		seatText := string(bySeat)
		seatPtr = &seatText
	}
	tag, err := QuerierFromContext(ctx, r.pool).Exec(ctx, `
		UPDATE crews
		SET paused_at = $2, paused_by_seat = $3
		WHERE id = $1 AND removed_at IS NULL
	`, crewID, pausedAt, seatPtr)
	if err != nil {
		return fmt.Errorf("set manual pause on crew %d: %w", crewID, err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (r *CrewRepo) ClearCrewPause(ctx context.Context, crewID int64) error {
	querier := QuerierFromContext(ctx, r.pool)
	if _, err := querier.Exec(ctx, `
		UPDATE crews
		SET paused_at = NULL, paused_by_seat = NULL
		WHERE id = $1
	`, crewID); err != nil {
		return fmt.Errorf("clear manual pause on crew %d: %w", crewID, err)
	}
	if _, err := querier.Exec(ctx, `
		DELETE FROM crew_seat_absences
		WHERE crew_id = $1
	`, crewID); err != nil {
		return fmt.Errorf("clear seat absences on crew %d: %w", crewID, err)
	}
	return nil
}

func (r *CrewRepo) LiftCrewAbsences(ctx context.Context, crewID int64, now time.Time) (bool, error) {
	tag, err := QuerierFromContext(ctx, r.pool).Exec(ctx, `
		UPDATE crew_seat_absences
		SET pause_lifted = TRUE, lifted_at = $2
		WHERE crew_id = $1 AND NOT pause_lifted
	`, crewID, now.UTC())
	if err != nil {
		return false, fmt.Errorf("lift seat absences on crew %d: %w", crewID, err)
	}
	return tag.RowsAffected() > 0, nil
}

func (r *CrewRepo) ApplyCrewAbsenceDiff(ctx context.Context, crewID int64, diff domain.CrewPauseDiff) ([]domain.SeatKey, bool, error) {
	querier := QuerierFromContext(ctx, r.pool)
	var mode string
	var pausedManually bool
	err := querier.QueryRow(ctx, `
		SELECT mode, paused_at IS NOT NULL
		FROM crews
		WHERE id = $1 AND removed_at IS NULL
		FOR NO KEY UPDATE
	`, crewID).Scan(&mode, &pausedManually)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("lock crew %d for seat absences: %w", crewID, err)
	}
	if domain.CrewMode(mode) != domain.CrewBlocks {
		return nil, false, nil
	}
	var hadUnlifted bool
	if err := querier.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM crew_seat_absences WHERE crew_id = $1 AND NOT pause_lifted)
	`, crewID).Scan(&hadUnlifted); err != nil {
		return nil, false, fmt.Errorf("check unlifted absences on crew %d: %w", crewID, err)
	}
	if len(diff.Remove) > 0 {
		keys := make([]string, len(diff.Remove))
		for i, key := range diff.Remove {
			keys[i] = string(key)
		}
		if _, err := querier.Exec(ctx, `
			DELETE FROM crew_seat_absences
			WHERE crew_id = $1 AND seat_key = ANY($2::text[])
		`, crewID, keys); err != nil {
			return nil, false, fmt.Errorf("remove seat absences on crew %d: %w", crewID, err)
		}
	}
	if len(diff.RemoveIfUnlifted) > 0 {
		keys := make([]string, len(diff.RemoveIfUnlifted))
		for i, key := range diff.RemoveIfUnlifted {
			keys[i] = string(key)
		}
		if _, err := querier.Exec(ctx, `
			DELETE FROM crew_seat_absences
			WHERE crew_id = $1 AND seat_key = ANY($2::text[]) AND NOT pause_lifted
		`, crewID, keys); err != nil {
			return nil, false, fmt.Errorf("remove unlifted seat absences on crew %d: %w", crewID, err)
		}
	}
	for _, abs := range diff.Upsert {
		if _, err := querier.Exec(ctx, `
			INSERT INTO crew_seat_absences (crew_id, seat_key, absent_since, pause_lifted, lifted_at, alerted_at)
			VALUES ($1, $2, $3, FALSE, NULL, NULL)
			ON CONFLICT (crew_id, seat_key) DO NOTHING
		`, crewID, string(abs.Seat), abs.AbsentSince.UTC()); err != nil {
			return nil, false, fmt.Errorf("upsert seat absence %q on crew %d: %w", abs.Seat, crewID, err)
		}
	}
	var needAlert []domain.SeatKey
	if err := eachRow(ctx, querier, func(rows pgx.Rows) error {
		var seat string
		if err := rows.Scan(&seat); err != nil {
			return err
		}
		needAlert = append(needAlert, domain.SeatKey(seat))
		return nil
	}, `
		SELECT seat_key
		FROM crew_seat_absences
		WHERE crew_id = $1 AND NOT pause_lifted AND alerted_at IS NULL
		ORDER BY seat_key
	`, crewID); err != nil {
		return nil, false, fmt.Errorf("list unalerted absences on crew %d: %w", crewID, err)
	}
	var hasUnliftedAfter bool
	if err := querier.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM crew_seat_absences WHERE crew_id = $1 AND NOT pause_lifted)
	`, crewID).Scan(&hasUnliftedAfter); err != nil {
		return nil, false, fmt.Errorf("check remaining absences on crew %d: %w", crewID, err)
	}
	resumedAuto := hadUnlifted && !hasUnliftedAfter && !pausedManually
	return needAlert, resumedAuto, nil
}

func (r *CrewRepo) PostCrewPauseAlert(ctx context.Context, ownerUserID, crewID int64, seats []domain.SeatKey, now time.Time) (int64, error) {
	if len(seats) == 0 {
		return 0, nil
	}
	querier := QuerierFromContext(ctx, r.pool)
	var threadID int64
	var threadOwnerID, teamID *int64
	var rawName, rawPlan string
	var nameKeyID, planKeyID *string
	err := querier.QueryRow(ctx, `
		SELECT t.id, t.owner_user_id, t.team_id, c.name, c.content_key_id, v.plan, v.content_key_id
		FROM crews c
		JOIN structure_versions v ON v.structure_id = c.structure_id AND v.number = c.version_number
		JOIN crew_threads ct ON ct.crew_id = c.id AND ct.plan_object = 'thread' AND ct.left_plan_at IS NULL
		JOIN threads t ON t.id = ct.thread_id AND t.state = 'open' AND t.archived_at IS NULL
		JOIN thread_participants tp ON tp.thread_id = t.id
		JOIN agents a ON a.id = tp.agent_id AND a.agent_type = 'human' AND a.user_id = $1
		WHERE c.id = $2 AND c.removed_at IS NULL
		ORDER BY ct.thread_id ASC
		LIMIT 1
	`, ownerUserID, crewID).Scan(&threadID, &threadOwnerID, &teamID, &rawName, &nameKeyID, &rawPlan, &planKeyID)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("find owner standing thread for crew %d alert: %w", crewID, err)
	}
	crewName, err := r.crypto.readContentText(domain.OwnerContentScope("crews", "name", ownerUserID), nameKeyID, rawName)
	if err != nil {
		return 0, fmt.Errorf("open crews.name %d: %w", crewID, err)
	}
	openedPlan, err := r.crypto.readContentText(domain.OwnerContentScope("structure_versions", "plan", ownerUserID), planKeyID, rawPlan)
	if err != nil {
		return 0, fmt.Errorf("open plan of crew %d: %w", crewID, err)
	}
	var plan domain.StructurePlan
	if err := json.Unmarshal([]byte(openedPlan), &plan); err != nil {
		return 0, fmt.Errorf("decode plan of crew %d: %w", crewID, err)
	}
	seatNames := make([]string, 0, len(seats))
	seatKeys := make([]string, 0, len(seats))
	for _, key := range seats {
		seatKeys = append(seatKeys, string(key))
		name := plan.NameOfSeat(key)
		if name == "" {
			name = string(key)
		}
		seatNames = append(seatNames, name)
	}
	pausedEv := domain.CrewPausedEvent{CrewID: crewID, CrewName: crewName, Seats: seatNames}
	eventName, eventData, err := domain.EncodeEventFields(pausedEv)
	if err != nil {
		return 0, fmt.Errorf("encode crew pause alert event for crew %d: %w", crewID, err)
	}
	if _, err := insertLaunchSystemMessage(ctx, querier, r.crypto, threadID, threadOwnerID, teamID, pausedEv.Line(), &eventName, eventName, eventData, now.UTC()); err != nil {
		return 0, err
	}
	if _, err := querier.Exec(ctx, `
		UPDATE crew_seat_absences
		SET alerted_at = $3
		WHERE crew_id = $1 AND seat_key = ANY($2::text[]) AND alerted_at IS NULL AND NOT pause_lifted
	`, crewID, seatKeys, now.UTC()); err != nil {
		return 0, fmt.Errorf("mark alerted absences on crew %d: %w", crewID, err)
	}
	return threadID, nil
}

func (r *CrewRepo) ResumeCrewOverdueWakeups(ctx context.Context, crewID int64, now time.Time, loc *time.Location) ([]domain.MissedWakeupNotice, error) {
	return resumeOverdueWakeupsForCrewTx(ctx, QuerierFromContext(ctx, r.pool), r.crypto, crewID, now.UTC(), loc)
}
