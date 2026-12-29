package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
	uiports "odea/server/internal/ports/ui"
)

var _ uiports.UIAutoHandoffRepository = (*UIRepo)(nil)

// GetAutoHandoffSettingsRow loads persisted auto-handoff and warm-hibernation columns for userID.
func (r *UIRepo) GetAutoHandoffSettingsRow(ctx context.Context, userID int64) (uiports.UIAutoHandoffSettingsRow, error) {
	var row uiports.UIAutoHandoffSettingsRow
	err := r.q(ctx).QueryRow(ctx, `
		SELECT auto_successor, auto_successor_threshold, auto_switch_on_unavailable, wakeups_paused,
		       warm_hibernate_enabled, warm_hibernate_idle_minutes, warm_hibernate_context_min,
		       warm_hibernate_fallback_requests, warm_hibernate_fallback_tokens
		FROM users
		WHERE id = $1
	`, userID).Scan(
		&row.Active, &row.Threshold, &row.OnUnavailable, &row.WakeupsPaused,
		&row.WarmHibernateEnabled, &row.WarmHibernateIdleMinutes, &row.WarmHibernateContextMin,
		&row.WarmHibernateFallbackRequests, &row.WarmHibernateFallbackTokens,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return uiports.UIAutoHandoffSettingsRow{}, domain.ErrNotFound
		}
		return uiports.UIAutoHandoffSettingsRow{}, fmt.Errorf("read auto-handoff settings: %w", err)
	}
	return row, nil
}

// CountTodayAutoHandoffs counts automatic handoffs requested by userID since dayStart.
func (r *UIRepo) CountTodayAutoHandoffs(ctx context.Context, userID int64, dayStart time.Time) (int64, error) {
	var count int64
	err := r.q(ctx).QueryRow(ctx, `
		SELECT COUNT(*)
		FROM handoffs
		WHERE owner_user_id = $1 AND trigger_kind = 'auto' AND requested_at >= $2
	`, userID, dayStart).Scan(&count)
	return count, err
}

// buildAutoHandoffSettingsUpdate builds the UPDATE users statement carrying
// exactly the fields the request provided, owner id last.
func buildAutoHandoffSettingsUpdate(update uiports.UIAutoHandoffSettingsUpdate, userID int64) (string, []any) {
	var sets []string
	var args []any
	add := func(field string, val any) {
		args = append(args, val)
		sets = append(sets, fmt.Sprintf("%s = $%d", field, len(args)))
	}
	if update.Active != nil {
		add("auto_successor", *update.Active)
	}
	if update.Threshold != nil {
		add("auto_successor_threshold", *update.Threshold)
	}
	if update.OnUnavailable != nil {
		add("auto_switch_on_unavailable", *update.OnUnavailable)
	}
	if update.WakeupsPaused != nil {
		add("wakeups_paused", *update.WakeupsPaused)
	}
	if update.WarmHibernateEnabled != nil {
		add("warm_hibernate_enabled", *update.WarmHibernateEnabled)
	}
	if update.WarmHibernateIdleMinutes != nil {
		add("warm_hibernate_idle_minutes", *update.WarmHibernateIdleMinutes)
	}
	if update.WarmHibernateContextMin != nil {
		add("warm_hibernate_context_min", *update.WarmHibernateContextMin)
	}
	if update.WarmHibernateFallbackRequests != nil {
		add("warm_hibernate_fallback_requests", *update.WarmHibernateFallbackRequests)
	}
	if update.WarmHibernateFallbackTokens != nil {
		add("warm_hibernate_fallback_tokens", *update.WarmHibernateFallbackTokens)
	}
	args = append(args, userID)
	return fmt.Sprintf("UPDATE users SET %s WHERE id = $%d", strings.Join(sets, ", "), len(args)), args
}

// UpdateAutoHandoffSettings updates auto-handoff settings for userID outside a wakeup-pause transition.
func (r *UIRepo) UpdateAutoHandoffSettings(ctx context.Context, userID int64, update uiports.UIAutoHandoffSettingsUpdate) error {
	query, args := buildAutoHandoffSettingsUpdate(update, userID)
	if _, err := r.q(ctx).Exec(ctx, query, args...); err != nil {
		return fmt.Errorf("update auto-handoff settings: %w", err)
	}
	return nil
}

// lockWakeupsPaused reads and row-locks the owner's wakeups_paused inside the tx.
func lockWakeupsPaused(ctx context.Context, q Querier, userID int64) (bool, error) {
	var wasPaused bool
	if err := q.QueryRow(ctx, `SELECT wakeups_paused FROM users WHERE id = $1 FOR UPDATE`, userID).Scan(&wasPaused); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return false, domain.ErrNotFound
		}
		return false, fmt.Errorf("lock user wakeups_paused %d: %w", userID, err)
	}
	return wasPaused, nil
}

// listOverdueWakeupsForResume reads the overdue active wake-ups of the owner,
// locked, in fire order.
func listOverdueWakeupsForResume(ctx context.Context, q Querier, userID int64, now time.Time) ([]domain.PausedWakeup, error) {
	rows, err := q.Query(ctx, `
		SELECT w.id, w.first_fire_at, w.interval_seconds, COALESCE(w.days, ''), w.ends_at, w.next_fire_at
		FROM wakeups w
		JOIN threads t ON t.id = w.thread_id
		JOIN agents a ON a.id = w.set_by_agent
		JOIN machines m ON m.id = a.machine_id
		WHERE m.owner_user_id = $1
		  AND w.state = 'active'
		  AND t.state = 'open'
		  AND w.next_fire_at IS NOT NULL
		  AND w.next_fire_at <= $2
		ORDER BY w.next_fire_at ASC, w.id ASC
		FOR UPDATE OF w
	`, userID, now)
	if err != nil {
		return nil, fmt.Errorf("list overdue wakeups on pause exit: %w", err)
	}
	defer rows.Close()
	var overdue []domain.PausedWakeup
	for rows.Next() {
		var item domain.PausedWakeup
		if err := rows.Scan(
			&item.ID,
			&item.FirstFireAt,
			&item.IntervalSeconds,
			&item.Days,
			&item.EndsAt,
			&item.NextFireAt,
		); err != nil {
			return nil, fmt.Errorf("scan overdue wakeup on pause exit: %w", err)
		}
		overdue = append(overdue, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate overdue wakeups on pause exit: %w", err)
	}
	return overdue, nil
}

func (r *UIRepo) applyWakeupResumeActions(ctx context.Context, querier Querier, actions []domain.WakeupResumeAction, now time.Time) error {
	for _, act := range actions {
		switch act.Kind {
		case domain.WakeupResumeReschedule:
			if _, err := querier.Exec(ctx, `
				UPDATE wakeups
				SET next_fire_at = $1
				WHERE id = $2 AND state = 'active'
			`, *act.NextFireAt, act.ID); err != nil {
				return fmt.Errorf("reschedule wakeup %d on pause exit: %w", act.ID, err)
			}
		case domain.WakeupResumeStop:
			locked, found, err := r.crypto.loadWakeupForUpdateByID(ctx, querier, act.ID)
			if err != nil {
				return err
			}
			if !found {
				continue
			}
			var reasonPtr *string
			if act.EndReason != "" {
				reason := act.EndReason
				reasonPtr = &reason
			}
			sealed, err := r.crypto.sealWakeupFields(locked.threadID, locked.body, reasonPtr)
			if err != nil {
				return err
			}
			if _, err := querier.Exec(ctx, `
				UPDATE wakeups
				SET state = $1,
				    body = $2,
				    end_reason = $3,
				    content_key_id = $4,
				    next_fire_at = NULL,
				    finished_at = $5
				WHERE id = $6 AND state = 'active'
			`, domain.WakeupStateStopped, sealed.body, sealed.endReason, sealed.keyID, now, act.ID); err != nil {
				return fmt.Errorf("stop wakeup %d on pause exit: %w", act.ID, err)
			}
		}
	}
	return nil
}

// UpdateAutoHandoffSettingsWithWakeupResumeTx atomically updates the owner's settings
// and, when wakeups_paused transitions from true to false, reschedules or stops
// overdue active wake-ups in the same transaction so leaving pause causes no burst.
func (r *UIRepo) UpdateAutoHandoffSettingsWithWakeupResumeTx(
	ctx context.Context,
	userID int64,
	nextPaused bool,
	update uiports.UIAutoHandoffSettingsUpdate,
	now time.Time,
	planResume func(overdue []domain.PausedWakeup) []domain.WakeupResumeAction,
) error {
	updateQuery, updateArgs := buildAutoHandoffSettingsUpdate(update, userID)
	return NewTxManager(r.pool).WithinTx(ctx, func(txCtx context.Context) error {
		q := r.q(txCtx)
		wasPaused, err := lockWakeupsPaused(txCtx, q, userID)
		if err != nil {
			return err
		}
		if _, err := q.Exec(txCtx, updateQuery, updateArgs...); err != nil {
			return fmt.Errorf("update auto-handoff settings: %w", err)
		}
		if wasPaused && !nextPaused {
			overdue, err := listOverdueWakeupsForResume(txCtx, q, userID, now)
			if err != nil {
				return err
			}
			actions := planResume(overdue)
			if err := r.applyWakeupResumeActions(txCtx, q, actions, now); err != nil {
				return err
			}
		}
		return nil
	})
}
