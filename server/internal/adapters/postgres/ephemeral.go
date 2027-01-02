package postgres

import (
	"cmp"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
)

// The four tables are PostgreSQL UNLOGGED (000002_ephemeral_solo.sql): their rows are lost on a crash.
type EphemeralStore struct {
	pool  *pgxpool.Pool
	clock ports.Clock
}

var (
	_ ports.PresenceStore  = (*EphemeralStore)(nil)
	_ ports.RateLimitStore = (*EphemeralStore)(nil)
	_ ports.KVStore        = (*EphemeralStore)(nil)
	_ ports.LockStore      = (*EphemeralStore)(nil)
	_ ports.ExpiryPurger   = (*EphemeralStore)(nil)
)

func NewEphemeralStore(pool *pgxpool.Pool, clock ports.Clock) *EphemeralStore {
	if clock == nil {
		clock = ports.RealClock{}
	}
	return &EphemeralStore{
		pool:  pool,
		clock: clock,
	}
}

const ephemeralPresenceColumnsSQL = `
	session_id, last_seen_at, last_pulse_at, pulse_state,
	waiting_until, last_read_at, presence, presence_note,
	presence_at, in_turn, activity_state, activity_detail,
	activity_since, activity_at, last_busy_at, expires_at, activity_background`

const ephemeralPresenceOnConflictSQL = `
ON CONFLICT (session_id) DO UPDATE SET
	last_seen_at        = EXCLUDED.last_seen_at,
	last_pulse_at       = EXCLUDED.last_pulse_at,
	pulse_state         = EXCLUDED.pulse_state,
	waiting_until       = EXCLUDED.waiting_until,
	last_read_at        = EXCLUDED.last_read_at,
	presence            = EXCLUDED.presence,
	presence_note       = EXCLUDED.presence_note,
	presence_at         = EXCLUDED.presence_at,
	in_turn             = EXCLUDED.in_turn,
	activity_state      = EXCLUDED.activity_state,
	activity_detail     = EXCLUDED.activity_detail,
	activity_since      = EXCLUDED.activity_since,
	activity_at         = EXCLUDED.activity_at,
	last_busy_at        = GREATEST(ephemeral_session_presence.last_busy_at, EXCLUDED.last_busy_at),
	expires_at          = EXCLUDED.expires_at,
	activity_background = EXCLUDED.activity_background`

func (s *EphemeralStore) UpsertPresence(ctx context.Context, p ports.SessionPresence, ttl time.Duration) error {
	if ttl <= 0 {
		return fmt.Errorf("postgres ephemeral: ttl must be positive: %w", domain.ErrInvalidInput)
	}
	now := s.clock.Now().UTC()
	lastSeen := p.LastSeenAt
	if lastSeen.IsZero() {
		lastSeen = now
	}
	expiresAt := now.Add(ttl)

	const q = `INSERT INTO ephemeral_session_presence (` + ephemeralPresenceColumnsSQL + `)
VALUES (
	$1, $2, $3, $4,
	$5, $6, $7, $8,
	$9, $10, $11, $12,
	$13, $14, $15, $16, $17
)` + ephemeralPresenceOnConflictSQL

	_, err := s.pool.Exec(ctx, q,
		p.SessionID,
		lastSeen.UTC(),
		utcTimePtr(p.LastPulseAt),
		nullableString(p.PulseState),
		utcTimePtr(p.WaitingUntil),
		utcTimePtr(p.LastReadAt),
		nullableString(p.Presence),
		nullableString(p.PresenceNote),
		utcTimePtr(p.PresenceAt),
		p.InTurn,
		nullableString(p.ActivityState),
		nullableString(p.ActivityDetail),
		utcTimePtr(p.ActivitySince),
		utcTimePtr(p.ActivityAt),
		utcTimePtr(p.LastBusyAt),
		expiresAt,
		p.ActivityBackground,
	)
	if err != nil {
		return fmt.Errorf("postgres ephemeral: upsert presence %d: %w", p.SessionID, err)
	}
	return nil
}

func hasDuplicatePresenceIDs(presences []ports.SessionPresence) bool {
	seen := make(map[int64]struct{}, len(presences))
	for _, p := range presences {
		if _, dup := seen[p.SessionID]; dup {
			return true
		}
		seen[p.SessionID] = struct{}{}
	}
	return false
}

func (s *EphemeralStore) UpsertPresencesBatch(ctx context.Context, presences []ports.SessionPresence, ttl time.Duration) error {
	if ttl <= 0 {
		return fmt.Errorf("postgres ephemeral: ttl must be positive: %w", domain.ErrInvalidInput)
	}
	if len(presences) == 0 {
		return nil
	}
	if hasDuplicatePresenceIDs(presences) {
		for _, p := range presences {
			if err := s.UpsertPresence(ctx, p, ttl); err != nil {
				return err
			}
		}
		return nil
	}
	// Fixed lock order so concurrent batches cannot deadlock on conflict rows.
	sorted := slices.Clone(presences)
	slices.SortFunc(sorted, func(a, b ports.SessionPresence) int { return cmp.Compare(a.SessionID, b.SessionID) })
	now := s.clock.Now().UTC()
	expiresAt := now.Add(ttl)
	count := len(sorted)
	ids := make([]int64, count)
	lastSeen := make([]time.Time, count)
	lastPulse := make([]*time.Time, count)
	pulseState := make([]*string, count)
	waitingUntil := make([]*time.Time, count)
	lastRead := make([]*time.Time, count)
	presence := make([]*string, count)
	presenceNote := make([]*string, count)
	presenceAt := make([]*time.Time, count)
	inTurn := make([]*bool, count)
	actState := make([]*string, count)
	actDetail := make([]*string, count)
	actSince := make([]*time.Time, count)
	actAt := make([]*time.Time, count)
	lastBusy := make([]*time.Time, count)
	exp := make([]time.Time, count)
	actBg := make([]bool, count)
	for i, pres := range sorted {
		seen := pres.LastSeenAt
		if seen.IsZero() {
			seen = now
		}
		ids[i] = pres.SessionID
		lastSeen[i] = seen.UTC()
		lastPulse[i] = utcTimePtr(pres.LastPulseAt)
		pulseState[i] = nullableString(pres.PulseState)
		waitingUntil[i] = utcTimePtr(pres.WaitingUntil)
		lastRead[i] = utcTimePtr(pres.LastReadAt)
		presence[i] = nullableString(pres.Presence)
		presenceNote[i] = nullableString(pres.PresenceNote)
		presenceAt[i] = utcTimePtr(pres.PresenceAt)
		inTurn[i] = pres.InTurn
		actState[i] = nullableString(pres.ActivityState)
		actDetail[i] = nullableString(pres.ActivityDetail)
		actSince[i] = utcTimePtr(pres.ActivitySince)
		actAt[i] = utcTimePtr(pres.ActivityAt)
		lastBusy[i] = utcTimePtr(pres.LastBusyAt)
		exp[i] = expiresAt
		actBg[i] = pres.ActivityBackground
	}
	const query = `INSERT INTO ephemeral_session_presence (` + ephemeralPresenceColumnsSQL + `)
SELECT * FROM unnest(
	$1::bigint[], $2::timestamptz[], $3::timestamptz[], $4::text[],
	$5::timestamptz[], $6::timestamptz[], $7::text[], $8::text[],
	$9::timestamptz[], $10::boolean[], $11::text[], $12::text[],
	$13::timestamptz[], $14::timestamptz[], $15::timestamptz[], $16::timestamptz[], $17::boolean[]
)` + ephemeralPresenceOnConflictSQL
	if _, err := s.pool.Exec(ctx, query,
		ids, lastSeen, lastPulse, pulseState,
		waitingUntil, lastRead, presence, presenceNote,
		presenceAt, inTurn, actState, actDetail,
		actSince, actAt, lastBusy, exp, actBg,
	); err != nil {
		return fmt.Errorf("postgres ephemeral: batch upsert presences (%d sessions): %w", count, err)
	}
	return nil
}

func (s *EphemeralStore) GetPresence(ctx context.Context, sessionID int64) (*ports.SessionPresence, error) {
	now := s.clock.Now().UTC()
	const q = `
SELECT
	session_id, last_seen_at, last_pulse_at, pulse_state,
	waiting_until, last_read_at, presence, presence_note,
	presence_at, in_turn, activity_state, activity_detail,
	activity_since, activity_at, last_busy_at, activity_background
FROM ephemeral_session_presence
WHERE session_id = $1 AND expires_at > $2`

	p, err := scanPresence(s.pool.QueryRow(ctx, q, sessionID, now))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("postgres ephemeral: get presence %d: %w", sessionID, err)
	}
	return &p, nil
}

func (s *EphemeralStore) GetPresences(ctx context.Context, sessionIDs []int64) (map[int64]ports.SessionPresence, error) {
	result := make(map[int64]ports.SessionPresence, len(sessionIDs))
	if len(sessionIDs) == 0 {
		return result, nil
	}

	now := s.clock.Now().UTC()
	const q = `
SELECT
	session_id, last_seen_at, last_pulse_at, pulse_state,
	waiting_until, last_read_at, presence, presence_note,
	presence_at, in_turn, activity_state, activity_detail,
	activity_since, activity_at, last_busy_at, activity_background
FROM ephemeral_session_presence
WHERE session_id = ANY($1) AND expires_at > $2`

	rows, err := s.pool.Query(ctx, q, sessionIDs, now)
	if err != nil {
		return nil, fmt.Errorf("postgres ephemeral: get presences: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		p, err := scanPresence(rows)
		if err != nil {
			return nil, fmt.Errorf("postgres ephemeral: scan presence: %w", err)
		}
		result[p.SessionID] = p
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("postgres ephemeral: iterate presences: %w", err)
	}
	return result, nil
}

func (s *EphemeralStore) DeletePresence(ctx context.Context, sessionID int64) error {
	if _, err := s.pool.Exec(ctx, `DELETE FROM ephemeral_session_presence WHERE session_id = $1`, sessionID); err != nil {
		return fmt.Errorf("postgres ephemeral: delete presence %d: %w", sessionID, err)
	}
	return nil
}

func (s *EphemeralStore) GetRateLimit(ctx context.Context, key string) (*ports.RateLimitState, error) {
	now := s.clock.Now().UTC()
	const q = `
SELECT failures, locks, until_at, updated_at
FROM ephemeral_rate_limits
WHERE key = $1 AND expires_at > $2`

	var st ports.RateLimitState
	err := s.pool.QueryRow(ctx, q, key, now).Scan(&st.Failures, &st.Locks, &st.Until, &st.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("postgres ephemeral: get rate limit %q: %w", key, err)
	}
	st.Until = st.Until.UTC()
	st.UpdatedAt = st.UpdatedAt.UTC()
	return &st, nil
}

func (s *EphemeralStore) SetRateLimit(ctx context.Context, key string, state ports.RateLimitState, ttl time.Duration) error {
	if ttl <= 0 {
		return fmt.Errorf("postgres ephemeral: ttl must be positive: %w", domain.ErrInvalidInput)
	}
	now := s.clock.Now().UTC()
	updatedAt := state.UpdatedAt
	if updatedAt.IsZero() {
		updatedAt = now
	}
	expiresAt := now.Add(ttl)

	const q = `
INSERT INTO ephemeral_rate_limits (key, failures, locks, until_at, updated_at, expires_at)
VALUES ($1, $2, $3, $4, $5, $6)
ON CONFLICT (key) DO UPDATE SET
	failures   = EXCLUDED.failures,
	locks      = EXCLUDED.locks,
	until_at   = EXCLUDED.until_at,
	updated_at = EXCLUDED.updated_at,
	expires_at = EXCLUDED.expires_at`

	_, err := s.pool.Exec(ctx, q,
		key,
		state.Failures,
		state.Locks,
		state.Until.UTC(),
		updatedAt.UTC(),
		expiresAt,
	)
	if err != nil {
		return fmt.Errorf("postgres ephemeral: set rate limit %q: %w", key, err)
	}
	return nil
}

func (s *EphemeralStore) DeleteRateLimit(ctx context.Context, key string) error {
	if _, err := s.pool.Exec(ctx, `DELETE FROM ephemeral_rate_limits WHERE key = $1`, key); err != nil {
		return fmt.Errorf("postgres ephemeral: delete rate limit %q: %w", key, err)
	}
	return nil
}

func (s *EphemeralStore) SetKV(ctx context.Context, key string, value []byte, ttl time.Duration) error {
	if ttl <= 0 {
		return fmt.Errorf("postgres ephemeral: ttl must be positive: %w", domain.ErrInvalidInput)
	}
	expiresAt := s.clock.Now().UTC().Add(ttl)
	const q = `
INSERT INTO ephemeral_kv (key, value, expires_at)
VALUES ($1, $2, $3)
ON CONFLICT (key) DO UPDATE SET
	value      = EXCLUDED.value,
	expires_at = EXCLUDED.expires_at`

	if _, err := s.pool.Exec(ctx, q, key, value, expiresAt); err != nil {
		return fmt.Errorf("postgres ephemeral: set kv %q: %w", key, err)
	}
	return nil
}

func (s *EphemeralStore) GetKV(ctx context.Context, key string) ([]byte, bool, error) {
	now := s.clock.Now().UTC()
	var val []byte
	err := s.pool.QueryRow(ctx,
		`SELECT value FROM ephemeral_kv WHERE key = $1 AND expires_at > $2`,
		key, now,
	).Scan(&val)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("postgres ephemeral: get kv %q: %w", key, err)
	}
	return val, true, nil
}

// Atomic: a value is handed out at most once.
func (s *EphemeralStore) GetAndDeleteKV(ctx context.Context, key string) ([]byte, bool, error) {
	now := s.clock.Now().UTC()
	var (
		val       []byte
		expiresAt time.Time
	)
	err := s.pool.QueryRow(ctx,
		`DELETE FROM ephemeral_kv WHERE key = $1 RETURNING value, expires_at`,
		key,
	).Scan(&val, &expiresAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("postgres ephemeral: get and delete kv %q: %w", key, err)
	}
	if !expiresAt.After(now) {
		return nil, false, nil
	}
	return val, true, nil
}

// Expired locks are taken over atomically, so two callers cannot both acquire one.
func (s *EphemeralStore) TryLock(ctx context.Context, name string, ttl time.Duration) (ports.Lease, bool, error) {
	if ttl <= 0 {
		return nil, false, fmt.Errorf("postgres ephemeral: ttl must be positive: %w", domain.ErrInvalidInput)
	}
	token, err := generateOwnerToken()
	if err != nil {
		return nil, false, fmt.Errorf("postgres ephemeral: generate lock token: %w", err)
	}
	now := s.clock.Now().UTC()
	expiresAt := now.Add(ttl)

	const q = `
INSERT INTO ephemeral_locks (name, owner, expires_at)
VALUES ($1, $2, $3)
ON CONFLICT (name) DO UPDATE
	SET owner = EXCLUDED.owner, expires_at = EXCLUDED.expires_at
	WHERE ephemeral_locks.expires_at <= $4
RETURNING owner`

	var owner string
	err = s.pool.QueryRow(ctx, q, name, token, expiresAt, now).Scan(&owner)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("postgres ephemeral: try lock %q: %w", name, err)
	}
	if owner != token {
		return nil, false, nil
	}
	return &pgLease{
		pool:  s.pool,
		name:  name,
		owner: token,
	}, true, nil
}

func (s *EphemeralStore) SweepExpired(ctx context.Context) (int64, error) {
	now := s.clock.Now().UTC()
	tables := []string{
		"ephemeral_session_presence",
		"ephemeral_rate_limits",
		"ephemeral_kv",
		"ephemeral_locks",
	}
	var total int64
	for _, tbl := range tables {
		tag, err := s.pool.Exec(ctx, "DELETE FROM "+tbl+" WHERE expires_at <= $1", now)
		if err != nil {
			return total, fmt.Errorf("postgres ephemeral: sweep %s: %w", tbl, err)
		}
		total += tag.RowsAffected()
	}
	return total, nil
}

type pgLease struct {
	pool  *pgxpool.Pool
	name  string
	owner string
}

func (l *pgLease) Release(ctx context.Context) error {
	if l == nil || l.pool == nil {
		return nil
	}
	_, err := l.pool.Exec(ctx,
		`DELETE FROM ephemeral_locks WHERE name = $1 AND owner = $2`,
		l.name, l.owner,
	)
	if err != nil {
		return fmt.Errorf("postgres ephemeral: release lock %q: %w", l.name, err)
	}
	return nil
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanPresence(row rowScanner) (ports.SessionPresence, error) {
	var (
		p              ports.SessionPresence
		pulseState     *string
		presence       *string
		presenceNote   *string
		activityState  *string
		activityDetail *string
	)
	err := row.Scan(
		&p.SessionID,
		&p.LastSeenAt,
		&p.LastPulseAt,
		&pulseState,
		&p.WaitingUntil,
		&p.LastReadAt,
		&presence,
		&presenceNote,
		&p.PresenceAt,
		&p.InTurn,
		&activityState,
		&activityDetail,
		&p.ActivitySince,
		&p.ActivityAt,
		&p.LastBusyAt,
		&p.ActivityBackground,
	)
	if err != nil {
		return ports.SessionPresence{}, err
	}
	p.LastSeenAt = p.LastSeenAt.UTC()
	p.LastPulseAt = utcTimePtr(p.LastPulseAt)
	p.WaitingUntil = utcTimePtr(p.WaitingUntil)
	p.LastReadAt = utcTimePtr(p.LastReadAt)
	p.PresenceAt = utcTimePtr(p.PresenceAt)
	p.ActivitySince = utcTimePtr(p.ActivitySince)
	p.ActivityAt = utcTimePtr(p.ActivityAt)
	p.LastBusyAt = utcTimePtr(p.LastBusyAt)
	if pulseState != nil {
		p.PulseState = *pulseState
	}
	if presence != nil {
		p.Presence = *presence
	}
	if presenceNote != nil {
		p.PresenceNote = *presenceNote
	}
	if activityState != nil {
		p.ActivityState = *activityState
	}
	if activityDetail != nil {
		p.ActivityDetail = *activityDetail
	}
	return p, nil
}

func nullableString(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func utcTimePtr(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	u := t.UTC()
	return &u
}

func generateOwnerToken() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(b[:]), nil
}
