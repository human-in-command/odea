package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
)

func crewIsPausedSQL(crewAlias string) string {
	return `(` + crewAlias + `.removed_at IS NULL AND ` + crewAlias + `.mode = 'block' AND (` + crewAlias + `.paused_at IS NOT NULL OR EXISTS (
		SELECT 1 FROM crew_seat_absences csa WHERE csa.crew_id = ` + crewAlias + `.id AND NOT csa.pause_lifted
	)))`
}

func handoffAwaitsSuccessorSQL(handoffAlias string) string {
	return `(` + handoffAlias + `.state IN ('hibernated', 'launch') OR (` + handoffAlias + `.state = 'handoff_note' AND ` + handoffAlias + `.deposited_at IS NOT NULL))`
}

func wakeupBelongsToCrewSQL(wakeupAlias, crewExpr string) string {
	return `(CASE WHEN ` + wakeupAlias + `.target_crew_id IS NOT NULL THEN ` + wakeupAlias + `.target_crew_id = ` + crewExpr + ` ELSE (
		EXISTS (SELECT 1 FROM crew_wakeups cw WHERE cw.wakeup_id = ` + wakeupAlias + `.id AND cw.crew_id = ` + crewExpr + `)
		OR EXISTS (SELECT 1 FROM crew_threads ct WHERE ct.thread_id = ` + wakeupAlias + `.thread_id AND ct.crew_id = ` + crewExpr + ` AND ct.left_plan_at IS NULL)
		OR EXISTS (
			SELECT 1 FROM thread_participants tp
			JOIN sessions s ON s.id = tp.session_id
			JOIN seat_holds sh ON sh.lineage_id = s.lineage_id
			WHERE tp.thread_id = ` + wakeupAlias + `.thread_id AND sh.crew_id = ` + crewExpr + ` AND sh.ended_at IS NULL
		)
		OR EXISTS (
			SELECT 1 FROM sessions s
			JOIN seat_holds sh ON sh.lineage_id = s.lineage_id
			WHERE s.id = ` + wakeupAlias + `.set_by_session AND sh.crew_id = ` + crewExpr + ` AND sh.ended_at IS NULL
		)
	) END)`
}

func wakeupIsSelfWakeupSQL(wakeupAlias string) string {
	return `(` + wakeupAlias + `.target_lineage_id IS NOT NULL OR (
		` + wakeupAlias + `.target_seats IS NULL
		AND ` + wakeupAlias + `.set_by_session IS NOT NULL
		AND NOT EXISTS (SELECT 1 FROM crew_wakeups cw WHERE cw.wakeup_id = ` + wakeupAlias + `.id)
		AND NOT EXISTS (
			SELECT 1 FROM thread_participants tp
			JOIN agents a ON a.id = tp.agent_id
			LEFT JOIN sessions s ON s.id = tp.session_id
			LEFT JOIN sessions setter ON setter.id = ` + wakeupAlias + `.set_by_session
			WHERE tp.thread_id = ` + wakeupAlias + `.thread_id
			  AND a.agent_type <> 'human'
			  AND (
			      tp.session_id IS NULL
			      OR COALESCE(s.lineage_id, -s.id) IS DISTINCT FROM COALESCE(setter.lineage_id, -setter.id)
			  )
			  AND (
			      tp.session_id IS NULL
			      OR s.ended_at IS NULL
			      OR EXISTS (
			          SELECT 1 FROM handoffs h
			          WHERE h.session_id = s.id
			            AND ` + handoffAwaitsSuccessorSQL("h") + `
			      )
			  )
		)
	))`
}

func wakeupBlockedByPausedCrewSQL(wakeupAlias string) string {
	return `(NOT ` + wakeupIsSelfWakeupSQL(wakeupAlias) + ` AND EXISTS (
		SELECT 1 FROM crews c
		WHERE ` + crewIsPausedSQL("c") + ` AND ` + wakeupBelongsToCrewSQL(wakeupAlias, "c.id") + `
	))`
}

func resumeOverdueWakeupsForCrewTx(
	ctx context.Context,
	querier Querier,
	crypto contentCrypto,
	crewID int64,
	now time.Time,
	loc *time.Location,
) ([]domain.MissedWakeupNotice, error) {
	rows, err := querier.Query(ctx, `
		SELECT w.id, w.first_fire_at, w.interval_seconds, COALESCE(w.days, ''), w.ends_at, w.next_fire_at
		FROM wakeups w
		JOIN threads t ON t.id = w.thread_id
		LEFT JOIN agents a ON a.id = w.set_by_agent
		LEFT JOIN machines m ON m.id = a.machine_id
		LEFT JOIN users u ON u.id = `+wakeupOwnerUserIDSQL+`
		WHERE w.state = 'active'
		  AND t.state = 'open'
		  AND w.paused_at IS NULL
		  AND NOT COALESCE(u.wakeups_paused, FALSE)
		  AND w.next_fire_at IS NOT NULL
		  AND w.next_fire_at <= $2
		  AND `+wakeupBelongsToCrewSQL("w", "$1")+`
		  AND NOT `+wakeupIsSelfWakeupSQL("w")+`
		  AND NOT `+wakeupBlockedByPausedCrewSQL("w")+`
		ORDER BY w.next_fire_at ASC, w.id ASC
		FOR UPDATE OF w
	`, crewID, now)
	if err != nil {
		return nil, fmt.Errorf("list overdue wakeups for crew %d resume: %w", crewID, err)
	}
	var overdue []domain.PausedWakeup
	for rows.Next() {
		var item domain.PausedWakeup
		if err := rows.Scan(&item.ID, &item.FirstFireAt, &item.IntervalSeconds, &item.Days, &item.EndsAt, &item.NextFireAt); err != nil {
			rows.Close()
			return nil, fmt.Errorf("scan overdue wakeup for crew %d resume: %w", crewID, err)
		}
		overdue = append(overdue, item)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	actions := domain.PlanPausedWakeupsResume(overdue, now, loc)
	return applyPausedWakeupResumeActionsTx(ctx, querier, crypto, actions, now)
}

func applyPausedWakeupResumeActionsTx(
	ctx context.Context,
	querier Querier,
	crypto contentCrypto,
	actions []domain.WakeupResumeAction,
	now time.Time,
) ([]domain.MissedWakeupNotice, error) {
	var notices []domain.MissedWakeupNotice
	for _, act := range actions {
		switch act.Kind {
		case domain.WakeupResumeReschedule:
			if _, err := querier.Exec(ctx, `
				UPDATE wakeups SET next_fire_at = $1 WHERE id = $2 AND state = 'active'
			`, *act.NextFireAt, act.ID); err != nil {
				return notices, fmt.Errorf("reschedule paused wakeup %d: %w", act.ID, err)
			}
		case domain.WakeupResumeStop:
			if err := stopPausedWakeupTx(ctx, querier, crypto, act.ID, act.EndReason, nil, now); err != nil {
				return notices, err
			}
		case domain.WakeupResumeReportMissed:
			notice, reported, err := reportMissedWakeupTx(ctx, querier, crypto, act, now)
			if err != nil {
				return notices, err
			}
			if reported {
				notices = append(notices, notice)
			}
		}
	}
	return notices, nil
}

func stopPausedWakeupTx(
	ctx context.Context,
	querier Querier,
	crypto contentCrypto,
	wakeupID int64,
	endReason string,
	missedDueAt *time.Time,
	now time.Time,
) error {
	locked, found, err := crypto.loadWakeupForUpdateByID(ctx, querier, wakeupID)
	if err != nil || !found {
		return err
	}
	var reasonPtr *string
	if endReason != "" {
		reason := endReason
		reasonPtr = &reason
	}
	sealed, err := crypto.sealWakeupFields(locked.threadID, locked.body, reasonPtr)
	if err != nil {
		return err
	}
	if _, err := querier.Exec(ctx, `
		UPDATE wakeups
		SET state = $1, body = $2, end_reason = $3, content_key_id = $4,
		    missed_due_at = $5, next_fire_at = NULL, finished_at = $6
		WHERE id = $7 AND state = 'active'
	`, domain.WakeupStateStopped, sealed.body, sealed.endReason, sealed.keyID, missedDueAt, now, wakeupID); err != nil {
		return fmt.Errorf("stop paused wakeup %d: %w", wakeupID, err)
	}
	return nil
}

func reportMissedWakeupTx(
	ctx context.Context,
	querier Querier,
	crypto contentCrypto,
	act domain.WakeupResumeAction,
	now time.Time,
) (domain.MissedWakeupNotice, bool, error) {
	locked, found, err := crypto.loadWakeupForUpdateByID(ctx, querier, act.ID)
	if err != nil || !found || act.MissedDueAt == nil {
		return domain.MissedWakeupNotice{}, false, err
	}
	reason := act.EndReason
	if reason == "" {
		reason = domain.WakeupEndReasonMissedDuringPause
	}
	sealed, err := crypto.sealWakeupFields(locked.threadID, locked.body, &reason)
	if err != nil {
		return domain.MissedWakeupNotice{}, false, err
	}
	dueAt := act.MissedDueAt.UTC()
	tag, err := querier.Exec(ctx, `
		UPDATE wakeups
		SET state = $1, body = $2, end_reason = $3, content_key_id = $4,
		    missed_due_at = $5, next_fire_at = NULL, finished_at = $6
		WHERE id = $7 AND state = 'active'
	`, domain.WakeupStateStopped, sealed.body, sealed.endReason, sealed.keyID, dueAt, now, act.ID)
	if err != nil {
		return domain.MissedWakeupNotice{}, false, fmt.Errorf("mark missed wakeup %d: %w", act.ID, err)
	}
	if tag.RowsAffected() == 0 {
		return domain.MissedWakeupNotice{}, false, nil
	}
	var ownerID, teamID *int64
	if err := querier.QueryRow(ctx, `SELECT owner_user_id, team_id FROM threads WHERE id = $1`, locked.threadID).Scan(&ownerID, &teamID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.MissedWakeupNotice{}, false, nil
		}
		return domain.MissedWakeupNotice{}, false, fmt.Errorf("load thread %d for missed wakeup %d: %w", locked.threadID, act.ID, err)
	}
	eventName, eventData, err := domain.EncodeEventFields(domain.WakeEvent{
		Actor:      domain.SystemEventActor(),
		HasNumber:  true,
		Number:     locked.number,
		What:       domain.WakeWhatStop,
		Reason:     reason,
		NextFireAt: dueAt.Format(time.RFC3339),
		Text:       locked.body,
	})
	if err != nil {
		return domain.MissedWakeupNotice{}, false, fmt.Errorf("encode missed wakeup %d event: %w", act.ID, err)
	}
	content := domain.WakeupMissedDuringPauseContent(locked.number, dueAt, locked.body)
	msgID, err := insertLaunchSystemMessage(ctx, querier, crypto, locked.threadID, ownerID, teamID, content, &eventName, eventName, eventData, now)
	if err != nil {
		return domain.MissedWakeupNotice{}, false, err
	}
	return domain.MissedWakeupNotice{
		ThreadID:  locked.threadID,
		WakeupID:  act.ID,
		Number:    locked.number,
		MessageID: msgID,
		DueAt:     dueAt,
	}, true, nil
}
