package postgres

// MessagingRepo wakeups: creation, listing, withdrawal, claiming and
// thread-wide stop.

import (
	"context"
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5"
	"odea/server/internal/domain"
	"sort"
	"time"
)

func (r *MessagingRepo) CreateWakeup(ctx context.Context, w domain.Wakeup) (domain.Wakeup, error) {
	q := QuerierFromContext(ctx, r.pool)

	// Lock the parent thread row inside the active transaction so per-thread
	// wakeup numbering is strictly monotonic without race conditions.
	var lockedID int64
	if err := q.QueryRow(ctx, `SELECT id FROM threads WHERE id = $1 FOR UPDATE`, w.ThreadID).Scan(&lockedID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.Wakeup{}, domain.ErrNotFound
		}
		return domain.Wakeup{}, fmt.Errorf("lock thread %d for wakeup: %w", w.ThreadID, err)
	}

	var nextNumber int
	if err := q.QueryRow(ctx, `SELECT COALESCE(MAX(number), 0) + 1 FROM wakeups WHERE thread_id = $1`, w.ThreadID).Scan(&nextNumber); err != nil {
		return domain.Wakeup{}, fmt.Errorf("next wakeup number in thread %d: %w", w.ThreadID, err)
	}

	var daysParam any
	if w.Days != "" {
		daysParam = w.Days
	}

	sealed, err := r.crypto.sealWakeupFields(w.ThreadID, w.Body, nil)
	if err != nil {
		return domain.Wakeup{}, err
	}

	var id int64
	err = q.QueryRow(ctx, `
		INSERT INTO wakeups (
			thread_id, number, body, content_key_id, first_fire_at, interval_seconds, days,
			ends_at, next_fire_at, set_by_agent, set_by_session, set_at, state
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, 'active')
		RETURNING id
	`, w.ThreadID, nextNumber, sealed.body, sealed.keyID, w.FirstFireAt, w.IntervalSeconds, daysParam,
		w.EndsAt, w.NextFireAt, w.SetByAgent, w.SetBySession, w.SetAt,
	).Scan(&id)
	if err != nil {
		return domain.Wakeup{}, fmt.Errorf("insert wakeup in thread %d: %w", w.ThreadID, err)
	}

	return r.scanWakeup(q.QueryRow(ctx, wakeupSelect+` WHERE wk.id = $1`, id))
}

func (r *MessagingRepo) ListWakeups(ctx context.Context, threadID int64, includeAll bool) ([]domain.Wakeup, error) {
	q := QuerierFromContext(ctx, r.pool)
	rows, err := q.Query(ctx, wakeupSelect+`
		WHERE wk.thread_id = $1
		  AND ($2::boolean OR wk.state = 'active')
		ORDER BY wk.number ASC
	`, threadID, includeAll)
	if err != nil {
		return nil, fmt.Errorf("list wakeups in thread %d: %w", threadID, err)
	}
	defer rows.Close()

	out := make([]domain.Wakeup, 0)
	for rows.Next() {
		item, err := r.scanWakeup(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate wakeups: %w", err)
	}
	if err := r.fillWakeupWithdrawnBy(ctx, threadID, out); err != nil {
		return nil, err
	}
	return out, nil
}

// fillWakeupWithdrawnBy names, for the withdrawn wakeups of the list, who
// withdrew them. The withdrawal system line of the thread is the one place
// that records it: event 'wake', reason 'withdrawn', the wakeup's number in
// its data, and the causer on the message. One query for the whole list.
func (r *MessagingRepo) fillWakeupWithdrawnBy(ctx context.Context, threadID int64, items []domain.Wakeup) error {
	if len(items) == 0 {
		return nil
	}
	q := QuerierFromContext(ctx, r.pool)
	numbers := make([]int, 0, len(items))
	for _, w := range items {
		if w.State == string(domain.WakeupStateWithdrawn) {
			numbers = append(numbers, w.Number)
		}
	}
	if len(numbers) == 0 {
		return nil
	}
	rows, err := q.Query(ctx, `
		SELECT (m.event_data->>'number')::int, a.id, a.name, COALESCE(mach.name, ''), COALESCE(a.agent_type, '')
		FROM messages m
		JOIN agents a ON a.id = m.caused_by_agent
		LEFT JOIN machines mach ON mach.id = a.machine_id
		WHERE m.thread_id = $1
		  AND m.event = 'wake'
		  AND m.event_data->>'reason' = 'withdrawn'
		  AND (CASE WHEN m.event_data->>'number' ~ '^[0-9]+$'
		            THEN (m.event_data->>'number')::int END) = ANY($2)
		ORDER BY m.id DESC
	`, threadID, numbers)
	if err != nil {
		return fmt.Errorf("list wakeup withdrawals in thread %d: %w", threadID, err)
	}
	defer rows.Close()
	byNumber := make(map[int]int, len(items))
	for i := range items {
		byNumber[items[i].Number] = i
	}
	seen := make(map[int]bool, len(items))
	for rows.Next() {
		var number int
		var agentID int64
		var name, machine, agentType string
		if err := rows.Scan(&number, &agentID, &name, &machine, &agentType); err != nil {
			return fmt.Errorf("scan wakeup withdrawal: %w", err)
		}
		idx, ok := byNumber[number]
		if !ok || seen[number] {
			continue
		}
		seen[number] = true
		items[idx].WithdrawnByAgent = agentID
		items[idx].WithdrawnByName = name
		items[idx].WithdrawnByMachine = machine
		items[idx].WithdrawnByType = agentType
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("iterate wakeup withdrawals: %w", err)
	}
	return nil
}

func (r *MessagingRepo) WithdrawWakeup(ctx context.Context, threadID int64, number int, reason string, at time.Time) (domain.Wakeup, error) {
	querier := QuerierFromContext(ctx, r.pool)
	effectiveReason := reason
	if effectiveReason == "" {
		effectiveReason = "withdrawn"
	}
	var (
		id          int64
		storedBody  string
		storedKeyID *string
		state       string
	)
	err := querier.QueryRow(ctx, `
		SELECT id, body, content_key_id, state
		FROM wakeups
		WHERE thread_id = $1 AND number = $2
		FOR UPDATE
	`, threadID, number).Scan(&id, &storedBody, &storedKeyID, &state)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.Wakeup{}, domain.ErrNotFound
		}
		return domain.Wakeup{}, fmt.Errorf("lock wakeup (%d, %d): %w", threadID, number, err)
	}
	if state != string(domain.WakeupStateActive) {
		return domain.Wakeup{}, domain.ErrConflict
	}
	plainBody, err := r.crypto.readContentText(domain.ThreadContentScope("wakeups", "body", threadID), storedKeyID, storedBody)
	if err != nil {
		return domain.Wakeup{}, fmt.Errorf("open wakeup %d body: %w", id, err)
	}
	sealed, err := r.crypto.sealWakeupFields(threadID, plainBody, &effectiveReason)
	if err != nil {
		return domain.Wakeup{}, err
	}
	if _, err := querier.Exec(ctx, `
		UPDATE wakeups
		SET state = 'withdrawn',
		    body = $2,
		    end_reason = $3,
		    content_key_id = $4,
		    next_fire_at = NULL,
		    finished_at = $5
		WHERE id = $1 AND state = 'active'
	`, id, sealed.body, sealed.endReason, sealed.keyID, at); err != nil {
		return domain.Wakeup{}, fmt.Errorf("withdraw wakeup (%d, %d): %w", threadID, number, err)
	}
	return r.scanWakeup(querier.QueryRow(ctx, wakeupSelect+` WHERE wk.id = $1`, id))
}

// ClaimDueWakeups locks and returns active wakeups due at or before now using
// FOR UPDATE SKIP LOCKED so multiple worker instances never fire the same
// reminder concurrently. Call inside TxManager.WithinTx.
func (r *MessagingRepo) ClaimDueWakeups(ctx context.Context, now time.Time, limit int) ([]domain.Wakeup, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	q := QuerierFromContext(ctx, r.pool)
	rows, err := q.Query(ctx, wakeupSelect+`
		WHERE wk.state = 'active'
		  AND wk.next_fire_at <= $1
		ORDER BY wk.next_fire_at ASC, wk.id ASC
		LIMIT $2
		FOR UPDATE OF wk SKIP LOCKED
	`, now, limit)
	if err != nil {
		return nil, fmt.Errorf("claim due wakeups: %w", err)
	}
	defer rows.Close()

	out := make([]domain.Wakeup, 0)
	for rows.Next() {
		item, err := r.scanWakeup(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate due wakeups: %w", err)
	}
	return out, nil
}

// StopActiveWakeupsForThread transitions all active wakeups on a thread to
// 'stopped' with the given end reason and returns their numbers in ascending
// order.
func (r *MessagingRepo) StopActiveWakeupsForThread(ctx context.Context, threadID int64, reason string, at time.Time) ([]int, error) {
	querier := QuerierFromContext(ctx, r.pool)
	locked, err := r.crypto.loadActiveThreadWakeupsForUpdate(ctx, querier, threadID)
	if err != nil {
		return nil, err
	}
	var reasonPtr *string
	if reason != "" {
		reasonPtr = &reason
	}
	var numbers []int
	for _, row := range locked {
		sealed, sealErr := r.crypto.sealWakeupFields(row.threadID, row.body, reasonPtr)
		if sealErr != nil {
			return nil, sealErr
		}
		if _, err := querier.Exec(ctx, `
			UPDATE wakeups
			SET state = $2,
			    body = $3,
			    end_reason = $4,
			    content_key_id = $5,
			    next_fire_at = NULL,
			    finished_at = $6
			WHERE id = $1 AND state = 'active'
		`, row.id, domain.WakeupStateStopped, sealed.body, sealed.endReason, sealed.keyID, at); err != nil {
			return nil, fmt.Errorf("stop active wakeups for thread %d: %w", threadID, err)
		}
		numbers = append(numbers, row.number)
	}
	sort.Ints(numbers)
	return numbers, nil
}

const wakeupSelect = `
	SELECT wk.id, wk.thread_id, wk.number, wk.body, wk.content_key_id, wk.first_fire_at,
	       wk.interval_seconds, COALESCE(wk.days, ''), wk.ends_at, wk.next_fire_at,
	       wk.fire_count, wk.last_fired_at, wk.last_message_id, wk.last_delivered_count,
	       wk.set_by_agent, wk.set_by_session, a.name, m.name,
	       COALESCE(a.agent_type, ''), wk.set_at, wk.state, wk.end_reason, wk.finished_at
	FROM wakeups wk
	JOIN agents a ON a.id = wk.set_by_agent
	JOIN machines m ON m.id = a.machine_id
`

func (r *MessagingRepo) scanWakeup(row rowScanner) (domain.Wakeup, error) {
	var (
		wakeup    domain.Wakeup
		keyID     *string
		endReason *string
	)
	err := row.Scan(
		&wakeup.ID, &wakeup.ThreadID, &wakeup.Number, &wakeup.Body, &keyID, &wakeup.FirstFireAt,
		&wakeup.IntervalSeconds, &wakeup.Days, &wakeup.EndsAt, &wakeup.NextFireAt,
		&wakeup.FireCount, &wakeup.LastFiredAt, &wakeup.LastMessageID, &wakeup.LastDeliveredCount,
		&wakeup.SetByAgent, &wakeup.SetBySession, &wakeup.SetByName, &wakeup.SetByMachine,
		&wakeup.SetByType, &wakeup.SetAt, &wakeup.State, &endReason, &wakeup.FinishedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.Wakeup{}, domain.ErrNotFound
		}
		return domain.Wakeup{}, fmt.Errorf("scan wakeup: %w", err)
	}
	if wakeup.Body, err = r.crypto.readContentText(domain.ThreadContentScope("wakeups", "body", wakeup.ThreadID), keyID, wakeup.Body); err != nil {
		return domain.Wakeup{}, fmt.Errorf("open wakeup %d body: %w", wakeup.ID, err)
	}
	if wakeup.EndReason, err = r.crypto.readOptionalContentText(domain.ThreadContentScope("wakeups", "end_reason", wakeup.ThreadID), keyID, endReason); err != nil {
		return domain.Wakeup{}, fmt.Errorf("open wakeup %d end_reason: %w", wakeup.ID, err)
	}
	return wakeup, nil
}
