package ports

import (
	"context"
	"time"
)

// SessionPresence holds volatile real-time liveness and activity for a session.
// Stored with a sliding TTL; absence means the session is not currently reporting.
type SessionPresence struct {
	SessionID      int64
	LastSeenAt     time.Time
	LastPulseAt    *time.Time
	PulseState     string // "", "alive_idle", "alive_busy"
	WaitingUntil   *time.Time
	LastReadAt     *time.Time
	Presence       string // "", "available", "busy", "away"
	PresenceNote   string
	PresenceAt     *time.Time
	InTurn         *bool
	ActivityState  string // "", "working", "waiting", "idle", "unknown"
	ActivityDetail string
	// ActivityBackground: only a background task runs behind the session.
	ActivityBackground bool
	ActivitySince      *time.Time
	ActivityAt         *time.Time
	// LastBusyAt is the last time the session was observed busy (in-turn,
	// working activity, or alive_busy pulse), updated monotonically. The
	// handoff-note reminder rule compares it with the signal acknowledgement.
	LastBusyAt *time.Time
}

// RateLimitState tracks login/auth throttling for a single key.
type RateLimitState struct {
	Failures  int
	Locks     int
	Until     time.Time
	UpdatedAt time.Time
}

// Lease represents an acquired distributed lock that must be released when done.
type Lease interface {
	Release(ctx context.Context) error
}

// PresenceStore manages volatile, TTL-scoped session presence and live activity.
type PresenceStore interface {
	UpsertPresence(ctx context.Context, p SessionPresence, ttl time.Duration) error
	GetPresence(ctx context.Context, sessionID int64) (*SessionPresence, error)
	GetPresences(ctx context.Context, sessionIDs []int64) (map[int64]SessionPresence, error)
	DeletePresence(ctx context.Context, sessionID int64) error
}

// RateLimitStore manages volatile, TTL-scoped login and auth throttling state.
type RateLimitStore interface {
	GetRateLimit(ctx context.Context, key string) (*RateLimitState, error)
	SetRateLimit(ctx context.Context, key string, state RateLimitState, ttl time.Duration) error
	DeleteRateLimit(ctx context.Context, key string) error
}

// KVStore manages volatile, short-lived key-value entries such as WebAuthn
// challenges and one-time nonces.
type KVStore interface {
	SetKV(ctx context.Context, key string, value []byte, ttl time.Duration) error
	GetKV(ctx context.Context, key string) ([]byte, bool, error)
	GetAndDeleteKV(ctx context.Context, key string) ([]byte, bool, error)
}

// ExpiryPurger removes volatile entries whose TTL has passed and returns how
// many it removed. A store that expires keys by itself has nothing to remove.
type ExpiryPurger interface {
	SweepExpired(ctx context.Context) (int64, error)
}

// LockStore manages volatile distributed mutual exclusion leases.
type LockStore interface {
	TryLock(ctx context.Context, name string, ttl time.Duration) (Lease, bool, error)
}
