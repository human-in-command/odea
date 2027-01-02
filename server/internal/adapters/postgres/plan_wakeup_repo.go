package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
	messagingports "odea/server/internal/ports/messaging"
	structuresports "odea/server/internal/ports/structures"
)

var (
	_ structuresports.PlanWakeupRepository = (*CrewRepo)(nil)
	_ messagingports.PlanWakeupRepository  = (*CrewRepo)(nil)
)

func CrewRepoFromMessaging(r *MessagingRepo) *CrewRepo {
	return &CrewRepo{pool: r.pool, crypto: r.crypto}
}

func (r *CrewRepo) FindThreadCrewAudience(ctx context.Context, threadID, sessionID int64) (domain.CrewAudience, bool, error) {
	var (
		audience  domain.CrewAudience
		isRemoved bool
	)
	err := QuerierFromContext(ctx, r.pool).QueryRow(ctx, `
		SELECT st.owner_user_id, `+holdsCrewSeatSQL("ct.crew_id")+`, c.removed_at IS NOT NULL
		FROM crew_threads ct
		JOIN crews c ON c.id = ct.crew_id
		JOIN structures st ON st.id = c.structure_id
		WHERE ct.thread_id = $1
	`, threadID, sessionID).Scan(&audience.OwnerUserID, &audience.HoldsSeat, &isRemoved)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.CrewAudience{}, false, nil
	}
	if err != nil {
		return domain.CrewAudience{}, false, fmt.Errorf("find crew audience of thread %d: %w", threadID, err)
	}
	return audience, !isRemoved, nil
}

func (r *CrewRepo) FindCrewWakeupAccess(ctx context.Context, threadID int64, number int) (domain.CrewWakeupAccess, bool, error) {
	var (
		access domain.CrewWakeupAccess
		mode   string
	)
	err := QuerierFromContext(ctx, r.pool).QueryRow(ctx, `
		SELECT st.owner_user_id, c.mode, c.removed_at IS NOT NULL
		FROM wakeups w
		JOIN crew_wakeups cw ON cw.wakeup_id = w.id
		JOIN crews c ON c.id = cw.crew_id
		JOIN structures st ON st.id = c.structure_id
		WHERE w.thread_id = $1 AND w.number = $2
	`, threadID, number).Scan(&access.OwnerUserID, &mode, &access.Removed)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.CrewWakeupAccess{}, false, nil
	}
	if err != nil {
		return domain.CrewWakeupAccess{}, false, fmt.Errorf("find crew access for wakeup (%d, %d): %w", threadID, number, err)
	}
	access.Mode = domain.CrewMode(mode)
	return access, true, nil
}

func (r *CrewRepo) ListPlanWakeups(ctx context.Context, threadID int64) ([]domain.PlanWakeupRecord, error) {
	querier := QuerierFromContext(ctx, r.pool)
	rows, err := querier.Query(ctx, `
		SELECT w.id, w.body, w.content_key_id, w.first_fire_at, w.interval_seconds, COALESCE(w.days, ''), w.next_fire_at, w.target_seats, w.state,
		       w.paused_at, COALESCE(w.paused_by_seat, '')
		FROM wakeups w
		JOIN crew_wakeups cw ON cw.wakeup_id = w.id
		WHERE w.thread_id = $1 AND w.state IN ('active', 'withdrawn', 'stopped')
		ORDER BY w.number DESC
	`, threadID)
	if err != nil {
		return nil, fmt.Errorf("list plan wakeups in thread %d: %w", threadID, err)
	}
	defer rows.Close()

	var out []domain.PlanWakeupRecord
	for rows.Next() {
		var (
			item  domain.PlanWakeupRecord
			keyID *string
			seats []string
			state string
			pause string
		)
		if err := rows.Scan(&item.ID, &item.Body, &keyID, &item.FirstFireAt, &item.IntervalSeconds, &item.Days, &item.NextFireAt, &seats, &state,
			&item.PausedAt, &pause); err != nil {
			return nil, fmt.Errorf("scan plan wakeup: %w", err)
		}
		if item.Body, err = r.crypto.readContentText(domain.ThreadContentScope("wakeups", "body", threadID), keyID, item.Body); err != nil {
			return nil, fmt.Errorf("open plan wakeup %d body: %w", item.ID, err)
		}
		item.Seats = seatKeysFromText(seats)
		item.State, item.PausedBySeat = domain.WakeupState(state), domain.SeatKey(pause)
		out = append(out, item)
	}
	return out, rows.Err()
}

func (r *CrewRepo) CreatePlanWakeups(ctx context.Context, origin domain.CrewThreadOrigin, wakeups []domain.Wakeup) error {
	if len(wakeups) == 0 {
		return nil
	}
	querier := QuerierFromContext(ctx, r.pool)
	messaging := &MessagingRepo{pool: r.pool, crypto: r.crypto}
	for _, w := range wakeups {
		created, err := messaging.CreateWakeup(ctx, w)
		if err != nil {
			return err
		}
		if _, err := querier.Exec(ctx, `
			INSERT INTO crew_wakeups (wakeup_id, crew_id, structure_id, version_number, plan_object, plan_key, plan_constraint)
			VALUES ($1, $2, $3, $4, $5, $6, 'wakeups')
		`, created.ID, origin.CrewID, origin.StructureID, origin.Version, string(origin.Kind), string(origin.Key)); err != nil {
			return fmt.Errorf("record crew wakeup %d: %w", created.ID, err)
		}
	}
	return nil
}

func (r *CrewRepo) StopPlanWakeups(ctx context.Context, wakeupIDs []int64, reason string, at time.Time) error {
	if len(wakeupIDs) == 0 {
		return nil
	}
	return r.stopCrewWakeupsWhere(ctx, `w.id = ANY($1::bigint[]) AND w.state = 'active'`, wakeupIDs, reason, at)
}

func (r *CrewRepo) StopCrewThreadWakeups(ctx context.Context, threadIDs []int64, reason string, at time.Time) error {
	if len(threadIDs) == 0 {
		return nil
	}
	return r.stopCrewWakeupsWhere(ctx, `w.thread_id = ANY($1::bigint[]) AND w.state = 'active' AND EXISTS (SELECT 1 FROM crew_wakeups cw WHERE cw.wakeup_id = w.id)`, threadIDs, reason, at)
}

func (r *CrewRepo) StopCrewWakeups(ctx context.Context, crewID int64, reason string, at time.Time) error {
	return r.stopCrewWakeupsWhere(ctx, `w.state = 'active' AND EXISTS (SELECT 1 FROM crew_wakeups cw WHERE cw.wakeup_id = w.id AND cw.crew_id = ANY($1::bigint[]))`, []int64{crewID}, reason, at)
}

func (r *CrewRepo) stopCrewWakeupsWhere(ctx context.Context, whereSQL string, ids []int64, reason string, stoppedAt time.Time) error {
	querier := QuerierFromContext(ctx, r.pool)
	rows, err := querier.Query(ctx, `
		SELECT w.id, w.thread_id, w.body, w.content_key_id
		FROM wakeups w
		WHERE `+whereSQL+`
		FOR UPDATE OF w
	`, ids)
	if err != nil {
		return fmt.Errorf("lock plan wakeups to stop: %w", err)
	}
	type lockedRow struct {
		id       int64
		threadID int64
		body     string
		keyID    *string
	}
	var locked []lockedRow
	for rows.Next() {
		var row lockedRow
		if err := rows.Scan(&row.id, &row.threadID, &row.body, &row.keyID); err != nil {
			rows.Close()
			return fmt.Errorf("scan locked plan wakeup: %w", err)
		}
		if row.body, err = r.crypto.readContentText(domain.ThreadContentScope("wakeups", "body", row.threadID), row.keyID, row.body); err != nil {
			rows.Close()
			return fmt.Errorf("open plan wakeup %d body: %w", row.id, err)
		}
		locked = append(locked, row)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	var reasonPtr *string
	if reason != "" {
		reasonPtr = &reason
	}
	for _, row := range locked {
		sealed, sealErr := r.crypto.sealWakeupFields(row.threadID, row.body, reasonPtr)
		if sealErr != nil {
			return sealErr
		}
		if _, err := querier.Exec(ctx, `
			UPDATE wakeups
			SET state = 'stopped',
			    body = $2,
			    end_reason = $3,
			    content_key_id = $4,
			    next_fire_at = NULL,
			    finished_at = $5
			WHERE id = $1 AND state = 'active'
		`, row.id, sealed.body, sealed.endReason, sealed.keyID, stoppedAt); err != nil {
			return fmt.Errorf("stop plan wakeup %d: %w", row.id, err)
		}
	}
	return nil
}
