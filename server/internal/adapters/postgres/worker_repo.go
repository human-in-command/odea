package postgres

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"odea/server/internal/domain"
	workerports "odea/server/internal/ports/worker"
)

// Worker repository core: locking, system messages, breadcrumbs,
// wakeups, guest gateways and encrypted secret expiry.

// WorkerRepo implements the worker domain persistence contracts backed by PostgreSQL.
type WorkerRepo struct {
	pool    *pgxpool.Pool
	lockSem chan struct{}
	crypto  contentCrypto
}

var (
	_ workerports.LockRepository         = (*WorkerRepo)(nil)
	_ workerports.ThreadOutputRepository = (*WorkerRepo)(nil)
	_ workerports.WakeupRepository       = (*WorkerRepo)(nil)
	_ workerports.GatewayRepository      = (*WorkerRepo)(nil)
	_ workerports.SecretRepository       = (*WorkerRepo)(nil)
)

// NewWorkerRepo creates a WorkerRepo bound to pool.
func NewWorkerRepo(pool *pgxpool.Pool) *WorkerRepo {
	// Cap concurrent advisory-lock holders below half of the pool size so
	// nested transactions inside worker ticks can never starve the pool.
	capLocks := 4
	if pool != nil {
		maxConns := int(pool.Config().MaxConns)
		if half := maxConns / 3; half < capLocks {
			capLocks = half
		}
	}
	if capLocks < 1 {
		capLocks = 1
	}
	return &WorkerRepo{
		pool:    pool,
		lockSem: make(chan struct{}, capLocks),
	}
}

func (r *WorkerRepo) WithContentEncryption(mode domain.ContentEncryptionMode, ring domain.SecretKeyRing) *WorkerRepo {
	if r == nil {
		return nil
	}
	r.crypto.configure(mode, ring)
	return r
}

// WithAdvisoryLock acquires a PostgreSQL session advisory lock on a dedicated
// pooled connection, executes fn, and unconditionally releases the lock and
// connection before returning. Returns acquired=false when another worker
// instance already holds lockKey.
func (r *WorkerRepo) WithAdvisoryLock(ctx context.Context, lockKey int64, fn func(ctx context.Context) error) (bool, error) {
	if r.lockSem != nil {
		select {
		case r.lockSem <- struct{}{}:
			defer func() { <-r.lockSem }()
		case <-ctx.Done():
			return false, ctx.Err()
		}
	}

	conn, err := r.pool.Acquire(ctx)
	if err != nil {
		return false, fmt.Errorf("acquire advisory lock conn: %w", err)
	}
	defer conn.Release()

	var acquired bool
	if err := conn.QueryRow(ctx, `SELECT pg_try_advisory_lock($1)`, lockKey).Scan(&acquired); err != nil {
		return false, fmt.Errorf("try advisory lock %d: %w", lockKey, err)
	}
	if !acquired {
		return false, nil
	}
	defer func() {
		unlockCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		if _, unlockErr := conn.Exec(unlockCtx, `SELECT pg_advisory_unlock($1)`, lockKey); unlockErr != nil {
			slog.WarnContext(unlockCtx, "release advisory lock", slog.Int64("lock_key", lockKey), slog.String("error", unlockErr.Error()))
		}
	}()

	if err := fn(ctx); err != nil {
		return true, err
	}
	return true, nil
}

// InsertSystemMessage inserts a system message into threadID if the thread is
// open (or recording its own cold-close transition), and updates the thread's
// last_message_id and last_activity_at.
func (r *WorkerRepo) InsertSystemMessage(
	ctx context.Context,
	threadID int64,
	content, event string,
	eventData []byte,
	causedByAgent, causedBySession *int64,
	now time.Time,
) (int64, bool, error) {
	return insertSystemMessage(ctx, QuerierFromContext(ctx, r.pool), threadID, content, event, eventData, causedByAgent, causedBySession, now, r.crypto)
}

func insertSystemMessage(
	ctx context.Context,
	q Querier,
	threadID int64,
	content, event string,
	eventData []byte,
	causedByAgent, causedBySession *int64,
	now time.Time,
	enc contentCrypto,
) (int64, bool, error) {
	var (
		state       string
		ownerUserID *int64
		teamID      *int64
	)
	err := q.QueryRow(ctx, `
		SELECT state, owner_user_id, team_id
		FROM threads
		WHERE id = $1
	`, threadID).Scan(&state, &ownerUserID, &teamID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return 0, false, nil
		}
		return 0, false, fmt.Errorf("load thread %d for system message: %w", threadID, err)
	}
	if state != domain.ThreadStateOpen && (state != domain.ThreadStateClosed || !domain.IsAutoCloseEvent(event)) {
		return 0, false, nil
	}
	if teamID != nil {
		var show bool
		if content, eventData, show = domain.TeamThreadSystemLine(event, content, eventData); !show {
			return 0, false, nil
		}
	}

	var evPtr *string
	if event != "" {
		evPtr = &event
	}
	silent := domain.IsSilentSystemMessage(domain.MessageKindSystem, event, eventData)
	sealedContent, sealedEventData, contentKeyID, err := enc.sealSystemMessage(threadID, content, eventData, false)
	if err != nil {
		return 0, false, err
	}
	var dataArg any
	if len(sealedEventData) > 0 {
		dataArg = sealedEventData
	}
	var msgID int64
	err = q.QueryRow(ctx, `
		INSERT INTO messages (
			thread_id, owner_user_id, team_id, kind,
			caused_by_agent, caused_by_session,
			content, event, event_data, created_at, silent, content_key_id
		) VALUES ($1, $2, $3, 'system', $4, $5, $6, $7, $8, $9, $10, $11)
		RETURNING id
	`, threadID, ownerUserID, teamID, causedByAgent, causedBySession, sealedContent, evPtr, dataArg, now, silent, contentKeyID).Scan(&msgID)
	if err != nil {
		return 0, false, fmt.Errorf("insert system message in thread %d: %w", threadID, err)
	}

	if _, err := q.Exec(ctx, `
		UPDATE threads
		SET last_message_id = $1,
		    last_activity_at = CASE WHEN state = 'open' THEN GREATEST(last_activity_at, $2) ELSE last_activity_at END
		WHERE id = $3
	`, msgID, now, threadID); err != nil {
		return 0, false, fmt.Errorf("update thread %d last_message_id: %w", threadID, err)
	}
	return msgID, true, nil
}

// GetThreadAudience loads the thread owner, team, and distinct participant
// machines and users for EventBus fan-out.
func (r *WorkerRepo) GetThreadAudience(ctx context.Context, threadID int64) (workerports.ThreadAudience, error) {
	q := QuerierFromContext(ctx, r.pool)
	out := workerports.ThreadAudience{ThreadID: threadID}
	err := q.QueryRow(ctx, `
		SELECT owner_user_id,
		       CASE WHEN COALESCE(team_visibility, 'team') = 'team' THEN team_id ELSE NULL END
		FROM threads
		WHERE id = $1
	`, threadID).Scan(&out.OwnerUserID, &out.TeamID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return out, domain.ErrNotFound
		}
		return out, fmt.Errorf("get thread %d audience: %w", threadID, err)
	}

	machSeen := make(map[int64]struct{})
	userSeen := make(map[int64]struct{})
	if out.OwnerUserID != nil && *out.OwnerUserID > 0 {
		userSeen[*out.OwnerUserID] = struct{}{}
		out.UserIDs = append(out.UserIDs, *out.OwnerUserID)
	}

	rows, err := q.Query(ctx, `
		SELECT DISTINCT m.id, m.owner_user_id
		FROM thread_participants tp
		JOIN agents a ON a.id = tp.agent_id
		JOIN machines m ON m.id = a.machine_id
		WHERE tp.thread_id = $1
	`, threadID)
	if err != nil {
		return out, fmt.Errorf("list thread %d participant audience: %w", threadID, err)
	}
	defer rows.Close()
	for rows.Next() {
		var mid, uid int64
		if err := rows.Scan(&mid, &uid); err != nil {
			return out, fmt.Errorf("scan thread %d audience: %w", threadID, err)
		}
		if mid > 0 {
			if _, ok := machSeen[mid]; !ok {
				machSeen[mid] = struct{}{}
				out.MachineIDs = append(out.MachineIDs, mid)
			}
		}
		if uid > 0 {
			if _, ok := userSeen[uid]; !ok {
				userSeen[uid] = struct{}{}
				out.UserIDs = append(out.UserIDs, uid)
			}
		}
	}
	return out, rows.Err()
}

// InsertBreadcrumb inserts a delivery breadcrumb row.
func (r *WorkerRepo) InsertBreadcrumb(
	ctx context.Context,
	toAgent int64,
	toSession, threadID *int64,
	kind, line string,
	fromAgent *int64,
	now time.Time,
) (int64, error) {
	querier := QuerierFromContext(ctx, r.pool)
	line = domain.TruncateBreadcrumbLine(line)
	storedLine, keyID, err := r.crypto.sealBreadcrumbLine(ctx, querier, toAgent, threadID, line)
	if err != nil {
		return 0, err
	}
	var id int64
	err = querier.QueryRow(ctx, `
		INSERT INTO breadcrumbs (to_agent, to_session, thread_id, kind, line, from_agent, created_at, content_key_id)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		RETURNING id
	`, toAgent, toSession, threadID, kind, storedLine, fromAgent, now, keyID).Scan(&id)
	if err != nil {
		return 0, fmt.Errorf("insert breadcrumb: %w", err)
	}
	return id, nil
}

// --- 1. Wakeups ---
func (r *WorkerRepo) ListWakeupsOnClosedThreads(ctx context.Context) ([]workerports.WakeupRow, error) {
	querier := QuerierFromContext(ctx, r.pool)
	rows, err := querier.Query(ctx, `
		SELECT w.id, w.thread_id, w.number, w.body, w.content_key_id, w.first_fire_at,
		       w.interval_seconds, COALESCE(w.days, ''), w.ends_at, w.next_fire_at,
		       w.fire_count, w.set_by_agent, w.set_by_session,
		       a.name, m.name, COALESCE(a.agent_type, ''),
		       t.state, t.scope, t.owner_user_id, t.team_id
		FROM wakeups w
		JOIN threads t ON t.id = w.thread_id
		JOIN agents a ON a.id = w.set_by_agent
		JOIN machines m ON m.id = a.machine_id
		WHERE w.state = 'active' AND t.state <> 'open'
		ORDER BY w.id ASC
	`)
	if err != nil {
		return nil, fmt.Errorf("list wakeups on closed threads: %w", err)
	}
	defer rows.Close()
	return r.scanWorkerWakeupRows(rows)
}

func (r *WorkerRepo) ClaimDueWakeups(ctx context.Context, now time.Time, limit int) ([]workerports.WakeupRow, error) {
	querier := QuerierFromContext(ctx, r.pool)
	if limit <= 0 {
		limit = 100
	}
	rows, err := querier.Query(ctx, `
		SELECT w.id, w.thread_id, w.number, w.body, w.content_key_id, w.first_fire_at,
		       w.interval_seconds, COALESCE(w.days, ''), w.ends_at, w.next_fire_at,
		       w.fire_count, w.set_by_agent, w.set_by_session,
		       a.name, m.name, COALESCE(a.agent_type, ''),
		       t.state, t.scope, t.owner_user_id, t.team_id
		FROM wakeups w
		JOIN threads t ON t.id = w.thread_id
		JOIN agents a ON a.id = w.set_by_agent
		JOIN machines m ON m.id = a.machine_id
		JOIN users u ON u.id = m.owner_user_id
		WHERE w.state = 'active'
		  AND w.next_fire_at <= $1
		  AND NOT u.wakeups_paused
		ORDER BY w.next_fire_at ASC, w.id ASC
		LIMIT $2
		FOR UPDATE OF w SKIP LOCKED
	`, now, limit)
	if err != nil {
		return nil, fmt.Errorf("claim due wakeups: %w", err)
	}
	defer rows.Close()
	return r.scanWorkerWakeupRows(rows)
}

func (r *WorkerRepo) scanWorkerWakeupRows(rows pgx.Rows) ([]workerports.WakeupRow, error) {
	var out []workerports.WakeupRow
	for rows.Next() {
		var (
			row                    workerports.WakeupRow
			keyID                  *string
			name, machine, agtType string
		)
		if err := rows.Scan(
			&row.ID, &row.ThreadID, &row.Number, &row.Body, &keyID, &row.FirstFireAt,
			&row.IntervalSeconds, &row.Days, &row.EndsAt, &row.NextFireAt,
			&row.FireCount, &row.SetByAgent, &row.SetBySession,
			&name, &machine, &agtType, &row.ThreadState, &row.ThreadScope,
			&row.ThreadOwnerID, &row.ThreadTeamID,
		); err != nil {
			return nil, fmt.Errorf("scan wakeup row: %w", err)
		}
		var err error
		if row.Body, err = r.crypto.readContentText(domain.ThreadContentScope("wakeups", "body", row.ThreadID), keyID, row.Body); err != nil {
			return nil, fmt.Errorf("open wakeup %d body: %w", row.ID, err)
		}
		row.SetByHandle = domain.AgentHandle(name, machine, agtType)
		out = append(out, row)
	}
	return out, rows.Err()
}

func (r *WorkerRepo) CountWakeupRecipients(ctx context.Context, threadID int64) (int, error) {
	q := QuerierFromContext(ctx, r.pool)
	var total int
	err := q.QueryRow(ctx, `
		SELECT (
			SELECT COUNT(DISTINCT s.id)
			FROM thread_participants tp
			JOIN agents a ON a.id = tp.agent_id
			JOIN sessions s ON s.agent_id = a.id
			WHERE tp.thread_id = $1
			  AND a.agent_type <> 'human'
			  AND s.ended_at IS NULL
			  AND (tp.session_id IS NULL OR tp.session_id = s.id)
		) + (
			SELECT COUNT(DISTINCT h.id)
			FROM thread_participants tp
			JOIN handoffs h ON h.session_id = tp.session_id
			WHERE tp.thread_id = $1
			  AND h.state = 'hibernated'
		)
	`, threadID).Scan(&total)
	if err != nil {
		return 0, fmt.Errorf("count wakeup recipients in thread %d: %w", threadID, err)
	}
	return total, nil
}

func (r *WorkerRepo) MarkWakeupFired(
	ctx context.Context,
	id int64,
	msgID int64,
	listeningCount int,
	nextFireAt *time.Time,
	state, endReason string,
	now time.Time,
) error {
	querier := QuerierFromContext(ctx, r.pool)
	var (
		finishedAt *time.Time
		reasonPtr  *string
	)
	if state != string(domain.WakeupStateActive) {
		finishedAt = &now
		if endReason != "" {
			reasonPtr = &endReason
		}
	}
	if reasonPtr == nil {
		_, err := querier.Exec(ctx, `
			UPDATE wakeups
			SET fire_count = fire_count + 1,
			    last_fired_at = $1,
			    last_message_id = $2,
			    last_delivered_count = $3,
			    next_fire_at = $4,
			    state = $5,
			    end_reason = NULL,
			    finished_at = $6
			WHERE id = $7 AND state = 'active'
		`, now, msgID, listeningCount, nextFireAt, state, finishedAt, id)
		if err != nil {
			return fmt.Errorf("mark wakeup %d fired: %w", id, err)
		}
		return nil
	}
	locked, found, err := r.crypto.loadWakeupForUpdateByID(ctx, querier, id)
	if err != nil || !found {
		return err
	}
	sealed, err := r.crypto.sealWakeupFields(locked.threadID, locked.body, reasonPtr)
	if err != nil {
		return err
	}
	_, err = querier.Exec(ctx, `
		UPDATE wakeups
		SET fire_count = fire_count + 1,
		    last_fired_at = $1,
		    last_message_id = $2,
		    last_delivered_count = $3,
		    next_fire_at = $4,
		    state = $5,
		    body = $6,
		    end_reason = $7,
		    content_key_id = $8,
		    finished_at = $9
		WHERE id = $10 AND state = 'active'
	`, now, msgID, listeningCount, nextFireAt, state, sealed.body, sealed.endReason, sealed.keyID, finishedAt, id)
	if err != nil {
		return fmt.Errorf("mark wakeup %d fired: %w", id, err)
	}
	return nil
}

func (r *WorkerRepo) StopWakeup(ctx context.Context, id int64, state, endReason string, now time.Time) (bool, error) {
	querier := QuerierFromContext(ctx, r.pool)
	var reasonPtr *string
	if endReason != "" {
		reasonPtr = &endReason
	}
	locked, found, err := r.crypto.loadWakeupForUpdateByID(ctx, querier, id)
	if err != nil || !found {
		return false, err
	}
	sealed, err := r.crypto.sealWakeupFields(locked.threadID, locked.body, reasonPtr)
	if err != nil {
		return false, err
	}
	tag, err := querier.Exec(ctx, `
		UPDATE wakeups
		SET state = $1,
		    body = $2,
		    end_reason = $3,
		    content_key_id = $4,
		    next_fire_at = NULL,
		    finished_at = $5
		WHERE id = $6 AND state = 'active'
	`, state, sealed.body, sealed.endReason, sealed.keyID, now, id)
	if err != nil {
		return false, fmt.Errorf("stop wakeup %d: %w", id, err)
	}
	return tag.RowsAffected() > 0, nil
}

// --- 2. Gateways ---
func (r *WorkerRepo) ListGatewaysToWatch(ctx context.Context, horizon, since time.Time) ([]workerports.GatewayRow, error) {
	q := QuerierFromContext(ctx, r.pool)
	rows, err := q.Query(ctx, `
		SELECT g.id, g.thread_id, g.name, g.agent_id,
		       g.created_at, g.expires_at, g.activated_at,
		       t.state, t.owner_user_id, t.team_id
		FROM gateways g
		JOIN threads t ON t.id = g.thread_id
		WHERE g.revoked_at IS NULL
		  AND t.state = 'open'
		  AND g.expires_at <= $1
		  AND g.expires_at >= $2
		ORDER BY g.expires_at ASC, g.id ASC
	`, horizon, since)
	if err != nil {
		return nil, fmt.Errorf("list gateways to watch: %w", err)
	}
	defer rows.Close()

	var out []workerports.GatewayRow
	for rows.Next() {
		var g workerports.GatewayRow
		if err := rows.Scan(
			&g.ID, &g.ThreadID, &g.Name, &g.AgentID,
			&g.CreatedAt, &g.ExpiresAt, &g.ActivatedAt,
			&g.ThreadState, &g.ThreadOwnerID, &g.ThreadTeamID,
		); err != nil {
			return nil, fmt.Errorf("scan gateway row: %w", err)
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

func (r *WorkerRepo) GatewayNoticeAlreadyPosted(ctx context.Context, threadID, gatewayID int64, stage string, deadline time.Time) (bool, error) {
	q := QuerierFromContext(ctx, r.pool)
	var exists bool
	err := q.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1
			FROM messages
			WHERE thread_id = $1
			  AND kind = 'system'
			  AND (
			      (event_data->>'by' = 'gateway'
			       AND event_data->>'gateway' = $2
			       AND event_data->>'stage' = $3
			       AND event_data->>'deadline' = $4)
			      OR (event_data->>'cause' = 'gateway'
			       AND event_data->'gateway'->>'gateway_id' = $2
			       AND event_data->'gateway'->>'step' = $3
			       AND event_data->'gateway'->>'deadline' = $4)
			  )
		)
	`, threadID, strconv.FormatInt(gatewayID, 10), stage, deadline.UTC().Format(time.RFC3339)).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("check gateway notice posted: %w", err)
	}
	return exists, nil
}

// --- 3. Secrets ---
func (r *WorkerRepo) ListPendingSecrets(ctx context.Context) ([]workerports.SecretCandidate, error) {
	q := QuerierFromContext(ctx, r.pool)
	rows, err := q.Query(ctx, `
		SELECT s.id, s.message_id, s.thread_id, s.expires_at,
		       (m.deleted_at IS NOT NULL) AS message_deleted,
		       COUNT(sr.session_id) AS total_count,
		       COUNT(sr.session_id) FILTER (WHERE sr.received_at IS NOT NULL) AS received_count,
		       COUNT(sr.session_id) FILTER (WHERE sr.received_at IS NULL AND sess.ended_at IS NULL) AS open_pending
		FROM secrets s
		JOIN messages m ON m.id = s.message_id
		LEFT JOIN secret_recipients sr ON sr.secret_id = s.id
		LEFT JOIN sessions sess ON sess.id = sr.session_id
		WHERE s.erased_at IS NULL
		GROUP BY s.id, m.deleted_at
		ORDER BY s.expires_at ASC, s.id ASC
	`)
	if err != nil {
		return nil, fmt.Errorf("list pending secrets: %w", err)
	}
	defer rows.Close()

	var out []workerports.SecretCandidate
	for rows.Next() {
		var c workerports.SecretCandidate
		if err := rows.Scan(
			&c.ID, &c.MessageID, &c.ThreadID, &c.ExpiresAt,
			&c.MessageDeleted, &c.TotalCount, &c.ReceivedCount, &c.OpenPending,
		); err != nil {
			return nil, fmt.Errorf("scan pending secret: %w", err)
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (r *WorkerRepo) EraseSecret(ctx context.Context, secretID int64, reason string, now time.Time) (bool, error) {
	q := QuerierFromContext(ctx, r.pool)
	tag, err := q.Exec(ctx, `
		UPDATE secrets
		SET erased_at = $1, erased_reason = $2
		WHERE id = $3 AND erased_at IS NULL
	`, now, reason, secretID)
	if err != nil {
		return false, fmt.Errorf("mark secret %d erased: %w", secretID, err)
	}
	if tag.RowsAffected() == 0 {
		return false, nil
	}
	if _, err := q.Exec(ctx, `DELETE FROM secret_plaintexts WHERE secret_id = $1`, secretID); err != nil {
		return false, fmt.Errorf("delete secret_plaintexts %d: %w", secretID, err)
	}
	return true, nil
}
