package httpx

import (
	"context"
	"net/http"
	"strings"
	"sync"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
)

const (
	// presenceOnlineWindow is how long an authenticated UI request keeps a user "online".
	presenceOnlineWindow = 2 * time.Minute
	// presenceRecentWindow is how long after the last activity a user is still "recent".
	presenceRecentWindow = 24 * time.Hour
)

// Human presence states exposed to the web interface.
const (
	PresenceOnline  = domain.HumanPresenceStateOnline
	PresenceRecent  = domain.HumanPresenceStateRecent
	PresenceOffline = domain.HumanPresenceStateOffline
)

type userPresenceEntry struct {
	lastSeen time.Time
	streams  int
}

// UserPresenceTracker keeps an in-memory, thread-safe record of when each
// signed-in human last used the web interface and how many live event
// streams they hold. It is intentionally lightweight: nothing is persisted.
type UserPresenceTracker struct {
	mu      sync.Mutex
	entries map[int64]*userPresenceEntry
}

// NewUserPresenceTracker returns an empty tracker.
func NewUserPresenceTracker() *UserPresenceTracker {
	return &UserPresenceTracker{entries: make(map[int64]*userPresenceEntry)}
}

func (t *UserPresenceTracker) entry(userID int64) *userPresenceEntry {
	e := t.entries[userID]
	if e == nil {
		e = &userPresenceEntry{}
		t.entries[userID] = e
	}
	return e
}

// Touch records an authenticated interface request for the user.
func (t *UserPresenceTracker) Touch(userID int64, now time.Time) {
	if t == nil || userID <= 0 {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if e := t.entry(userID); now.After(e.lastSeen) {
		e.lastSeen = now
	}
}

// StreamOpened records a new live event stream for the user.
func (t *UserPresenceTracker) StreamOpened(userID int64, now time.Time) {
	if t == nil || userID <= 0 {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	e := t.entry(userID)
	e.streams++
	if now.After(e.lastSeen) {
		e.lastSeen = now
	}
}

// StreamClosed records the end of a live event stream for the user.
func (t *UserPresenceTracker) StreamClosed(userID int64, now time.Time) {
	if t == nil || userID <= 0 {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	e := t.entry(userID)
	if e.streams > 0 {
		e.streams--
	}
	if now.After(e.lastSeen) {
		e.lastSeen = now
	}
}

// Known reports whether the tracker holds any record for the user.
func (t *UserPresenceTracker) Known(userID int64) bool {
	if t == nil {
		return false
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	_, ok := t.entries[userID]
	return ok
}

// Snapshot returns the user's presence at `now`. `fallback` is an optional
// persisted last-activity time used when it is more recent than the memory
// record (for example right after a server restart).
func (t *UserPresenceTracker) Snapshot(userID int64, now time.Time, fallback *time.Time) *UiUserPresence {
	var lastSeen time.Time
	streams := 0
	if t != nil {
		t.mu.Lock()
		if e := t.entries[userID]; e != nil {
			lastSeen = e.lastSeen
			streams = e.streams
		}
		t.mu.Unlock()
	}
	if fallback != nil && fallback.After(lastSeen) {
		lastSeen = *fallback
	}
	return buildPresence(lastSeen, streams, now)
}

// UiUserPresence is the public presence object of a human user: all four keys
// are always on the wire, the nullable ones as null.
type UiUserPresence struct {
	State      domain.HumanPresenceState `json:"state"`
	LastSeenAt *string                   `json:"last_seen_at"`
	SinceS     *int64                    `json:"since_s"`
	Online     bool                      `json:"online"`
}

// buildPresence derives the public presence object from a last-activity time
// and the number of live streams.
func buildPresence(lastSeen time.Time, streams int, now time.Time) *UiUserPresence {
	if lastSeen.IsZero() && streams <= 0 {
		return &UiUserPresence{State: PresenceOffline}
	}
	if lastSeen.IsZero() || lastSeen.After(now) {
		lastSeen = now
	}
	since := int64(now.Sub(lastSeen) / time.Second)
	state := PresenceOffline
	switch {
	case streams > 0 || now.Sub(lastSeen) <= presenceOnlineWindow:
		state = PresenceOnline
	case now.Sub(lastSeen) <= presenceRecentWindow:
		state = PresenceRecent
	}
	at := lastSeen.UTC().Format(time.RFC3339Nano)
	return &UiUserPresence{
		State:      state,
		LastSeenAt: &at,
		SinceS:     &since,
		Online:     state == PresenceOnline,
	}
}

// loadPersistedActivity returns, for users the tracker has not seen yet, the
// latest persisted sign of activity (interface login or human message).
func (rd *ReadModel) loadPersistedActivity(ctx context.Context, userIDs []int64) map[int64]time.Time {
	out := make(map[int64]time.Time)
	if rd.UI == nil || len(userIDs) == 0 {
		return out
	}
	persisted, err := rd.UI.ListPersistedUserActivity(ctx, userIDs)
	if err != nil {
		return out
	}
	return persisted
}

// PresenceForUsers returns the presence object of each requested user.
func (rd *ReadModel) PresenceForUsers(ctx context.Context, userIDs []int64) map[int64]*UiUserPresence {
	out := make(map[int64]*UiUserPresence, len(userIDs))
	if len(userIDs) == 0 {
		return out
	}
	now := rd.Clock.Now().UTC()
	var unknown []int64
	for _, id := range userIDs {
		if id > 0 && !rd.PresenceTracker.Known(id) {
			unknown = append(unknown, id)
		}
	}
	persisted := rd.loadPersistedActivity(ctx, unknown)
	for _, id := range userIDs {
		if id <= 0 {
			continue
		}
		var fb *time.Time
		if at, ok := persisted[id]; ok {
			fb = &at
		}
		out[id] = rd.PresenceTracker.Snapshot(id, now, fb)
	}
	return out
}

// FormatLastMessageFields derives the public last_message_at (RFC3339 or nil)
// and last_message_since_s (int64 seconds or nil) pair from an optional timestamp.
func FormatLastMessageFields(at *time.Time, now time.Time) (*string, *int64) {
	if at == nil || at.IsZero() {
		return nil, nil
	}
	since := int64(now.Sub(*at) / time.Second)
	if since < 0 {
		since = 0
	}
	s := at.UTC().Format(time.RFC3339Nano)
	return &s, &since
}

// LastMessageForUsers returns, for each requested user ID, the timestamp of
// their latest non-system human message. When threadID > 0, it scopes to that
// single thread; otherwise it scopes across all threads visible to viewerUserID
// in a single batched query.
func (rd *ReadModel) LastMessageForUsers(ctx context.Context, viewerUserID int64, userIDs []int64, threadID int64) map[int64]time.Time {
	out := make(map[int64]time.Time)
	if rd.UI == nil || len(userIDs) == 0 {
		return out
	}
	res, err := rd.UI.ListLastHumanMessages(ctx, viewerUserID, userIDs, threadID)
	if err != nil {
		return out
	}
	return res
}

// PresenceMiddleware marks the authenticated human as active on every
// interface request.
func PresenceMiddleware(tracker *UserPresenceTracker, clock ports.Clock, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/v3/ui/") {
			if actor, ok := ActorFromContext(r.Context()); ok && actor.IsAuthenticated() && actor.UserID > 0 &&
				actor.Kind == domain.ActorOperator {
				tracker.Touch(actor.UserID, clock.Now().UTC())
			}
		}
		next.ServeHTTP(w, r)
	})
}

// GetSessionPresences reads the live presence of sessions; nil without a store
// or on a failed read.
func GetSessionPresences(ctx context.Context, ephemeral ports.EphemeralStore, sessionIDs []int64) map[int64]ports.SessionPresence {
	if ephemeral == nil || len(sessionIDs) == 0 {
		return nil
	}
	pm, err := ephemeral.GetPresences(ctx, sessionIDs)
	if err != nil {
		return nil
	}
	return pm
}

// IsPresenceActivityStale reports whether pres has no fresh activity timestamp.
func IsPresenceActivityStale(now time.Time, pres *ports.SessionPresence) bool {
	if pres == nil {
		return true
	}
	refAt := pres.ActivityAt
	if refAt == nil && !pres.LastSeenAt.IsZero() {
		t := pres.LastSeenAt
		refAt = &t
	}
	return refAt != nil && now.Sub(*refAt) > ActivityStaleWindow
}
