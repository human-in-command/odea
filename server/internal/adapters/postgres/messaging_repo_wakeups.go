package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
)

func (r *MessagingRepo) CreateWakeup(ctx context.Context, w domain.Wakeup) (domain.Wakeup, error) {
	q := QuerierFromContext(ctx, r.pool)

	// Per-thread wakeup numbers must stay strictly monotonic, so the parent thread row is locked first.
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

	var endReasonPtr *string
	if w.EndReason != "" {
		endReason := w.EndReason
		endReasonPtr = &endReason
	}
	sealed, err := r.crypto.sealWakeupFields(w.ThreadID, w.Body, endReasonPtr)
	if err != nil {
		return domain.Wakeup{}, err
	}

	state := w.State
	if state == "" {
		state = string(domain.WakeupStateActive)
	}

	var (
		targetCrewID *int64
		seatsParam   []string
	)
	if len(w.TargetSeats) > 0 {
		targetCrewID = w.TargetCrewID
		seatsParam = textKeys(w.TargetSeats)
	}

	var id int64
	err = q.QueryRow(ctx, `
		INSERT INTO wakeups (
			thread_id, number, body, content_key_id, first_fire_at, interval_seconds, days,
			ends_at, next_fire_at, set_by_agent, set_by_session, set_at, state, end_reason, finished_at,
			target_crew_id, target_seats, target_lineage_id, paused_at, paused_by_seat
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, NULLIF($10::bigint, 0), $11, $12, $13, $14, $15, $16, $17, $18, $19, NULLIF($20::text, ''))
		RETURNING id
	`, w.ThreadID, nextNumber, sealed.body, sealed.keyID, w.FirstFireAt, w.IntervalSeconds, daysParam,
		w.EndsAt, w.NextFireAt, w.SetByAgent, w.SetBySession, w.SetAt, state, sealed.endReason, w.FinishedAt,
		targetCrewID, seatsParam, w.TargetLineageID, w.PausedAt, string(w.PausedBySeat),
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

// Withdrawers are read from the thread's withdrawal system line (event 'wake', reason 'withdrawn'),
// the only place that records them.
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

// FOR UPDATE SKIP LOCKED: several worker instances never fire the same reminder.
// Call inside TxManager.WithinTx.
func (r *MessagingRepo) ClaimDueWakeups(ctx context.Context, now time.Time, limit int) ([]domain.Wakeup, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	q := QuerierFromContext(ctx, r.pool)
	rows, err := q.Query(ctx, wakeupSelect+`
		WHERE wk.state = 'active'
		  AND wk.next_fire_at <= $1
		  AND wk.paused_at IS NULL
		  AND NOT `+wakeupBlockedByPausedCrewSQL("wk")+`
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
	       COALESCE(wk.set_by_agent, 0), wk.set_by_session, COALESCE(a.name, ''), COALESCE(m.name, ''),
	       COALESCE(a.agent_type, ''), wk.set_at, wk.state, wk.end_reason, wk.finished_at,
	       wk.target_crew_id, wk.target_seats, wk.target_lineage_id,
	       wk.paused_at, COALESCE(wk.paused_by_seat, ''), wk.missed_due_at
	FROM wakeups wk
	LEFT JOIN agents a ON a.id = wk.set_by_agent
	LEFT JOIN machines m ON m.id = a.machine_id
`

func seatKeysFromText(raw []string) []domain.SeatKey {
	if len(raw) == 0 {
		return nil
	}
	out := make([]domain.SeatKey, len(raw))
	for i, s := range raw {
		out[i] = domain.SeatKey(s)
	}
	return out
}

func (r *MessagingRepo) ResolveSessionLineageID(ctx context.Context, sessionID int64) (int64, error) {
	var lineageID int64
	err := QuerierFromContext(ctx, r.pool).QueryRow(ctx, `SELECT COALESCE(lineage_id, 0) FROM sessions WHERE id = $1`, sessionID).Scan(&lineageID)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("resolve session %d lineage: %w", sessionID, err)
	}
	return lineageID, nil
}

func (r *MessagingRepo) FindThreadCrewPlan(ctx context.Context, threadID int64) (domain.CrewThreadOrigin, domain.StructurePlan, bool, bool, error) {
	var (
		origin        domain.CrewThreadOrigin
		kind, key     string
		seat          string
		crewName      string
		crewKeyID     *string
		ownerUserID   int64
		stored, keyID *string
		isRemoved     bool
	)
	err := QuerierFromContext(ctx, r.pool).QueryRow(ctx, `
		SELECT ct.thread_id, ct.crew_id, c.name, c.content_key_id, c.structure_id, c.version_number, ct.plan_object, ct.plan_key,
		       COALESCE(ct.opened_by_seat, ''), ct.plan_object = 'thread' AND ct.left_plan_at IS NULL,
		       c.removed_at IS NOT NULL, st.owner_user_id, v.plan, v.content_key_id
		FROM crew_threads ct
		JOIN crews c ON c.id = ct.crew_id
		JOIN structures st ON st.id = c.structure_id
		JOIN structure_versions v ON v.structure_id = c.structure_id AND v.number = c.version_number
		WHERE ct.thread_id = $1
	`, threadID).Scan(&origin.ThreadID, &origin.CrewID, &crewName, &crewKeyID, &origin.StructureID, &origin.Version, &kind, &key, &seat, &origin.IsKept, &isRemoved, &ownerUserID, &stored, &keyID)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.CrewThreadOrigin{}, domain.StructurePlan{}, false, false, nil
	}
	if err != nil {
		return domain.CrewThreadOrigin{}, domain.StructurePlan{}, false, false, fmt.Errorf("find crew plan of thread %d: %w", threadID, err)
	}
	if origin.CrewName, err = r.crypto.readContentText(domain.OwnerContentScope("crews", "name", ownerUserID), crewKeyID, crewName); err != nil {
		return domain.CrewThreadOrigin{}, domain.StructurePlan{}, false, false, fmt.Errorf("open crew name of thread %d: %w", threadID, err)
	}
	origin.Kind = domain.StructureObject(kind)
	origin.Key = domain.PlanThreadKey(key)
	origin.OpenedBy = domain.SeatKey(seat)
	var plan domain.StructurePlan
	if stored != nil {
		opened, decErr := r.crypto.readContentText(domain.OwnerContentScope("structure_versions", "plan", ownerUserID), keyID, *stored)
		if decErr != nil {
			return domain.CrewThreadOrigin{}, domain.StructurePlan{}, false, false, fmt.Errorf("open crew plan of thread %d: %w", threadID, decErr)
		}
		if err := json.Unmarshal([]byte(opened), &plan); err != nil {
			return domain.CrewThreadOrigin{}, domain.StructurePlan{}, false, false, fmt.Errorf("decode crew plan of thread %d: %w", threadID, err)
		}
	}
	origin = origin.PlannedIn(plan)
	return origin, plan, isRemoved, true, nil
}

func (r *MessagingRepo) scanWakeup(row rowScanner) (domain.Wakeup, error) {
	var (
		wakeup       domain.Wakeup
		keyID        *string
		endReason    *string
		targetSeats  []string
		pausedBySeat string
	)
	err := row.Scan(
		&wakeup.ID, &wakeup.ThreadID, &wakeup.Number, &wakeup.Body, &keyID, &wakeup.FirstFireAt,
		&wakeup.IntervalSeconds, &wakeup.Days, &wakeup.EndsAt, &wakeup.NextFireAt,
		&wakeup.FireCount, &wakeup.LastFiredAt, &wakeup.LastMessageID, &wakeup.LastDeliveredCount,
		&wakeup.SetByAgent, &wakeup.SetBySession, &wakeup.SetByName, &wakeup.SetByMachine,
		&wakeup.SetByType, &wakeup.SetAt, &wakeup.State, &endReason, &wakeup.FinishedAt,
		&wakeup.TargetCrewID, &targetSeats, &wakeup.TargetLineageID,
		&wakeup.PausedAt, &pausedBySeat, &wakeup.MissedDueAt,
	)
	wakeup.TargetSeats = seatKeysFromText(targetSeats)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.Wakeup{}, domain.ErrNotFound
		}
		return domain.Wakeup{}, fmt.Errorf("scan wakeup: %w", err)
	}
	wakeup.PausedBySeat = domain.SeatKey(pausedBySeat)
	if wakeup.Body, err = r.crypto.readContentText(domain.ThreadContentScope("wakeups", "body", wakeup.ThreadID), keyID, wakeup.Body); err != nil {
		return domain.Wakeup{}, fmt.Errorf("open wakeup %d body: %w", wakeup.ID, err)
	}
	if wakeup.EndReason, err = r.crypto.readOptionalContentText(domain.ThreadContentScope("wakeups", "end_reason", wakeup.ThreadID), keyID, endReason); err != nil {
		return domain.Wakeup{}, fmt.Errorf("open wakeup %d end_reason: %w", wakeup.ID, err)
	}
	return wakeup, nil
}
