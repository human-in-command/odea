// Package reqcache holds per-request memoization shared between HTTP handlers and the
// PostgreSQL adapter, like dbtrace: handlers attach a cache to the context, the adapter
// uses it when present. It depends on nothing but the domain.
package reqcache

import (
	"context"

	"odea/server/internal/domain"
)

type projectIndexesKey struct{}

// OwnerIndex is one owner's project index and the repository each responder agent
// answers for.
type OwnerIndex struct {
	Index      *domain.ProjectIndex
	Responders map[int64]int64
}

// ProjectIndexes keeps the project indexes loaded for public-name resolution during one
// request. A request runs on one goroutine, and only read-only routes attach it.
type ProjectIndexes struct {
	byOwner map[int64]OwnerIndex
}

// WithProjectIndexes returns a context under which each owner's project index (four
// queries) is read at most once, however many times public names are resolved.
func WithProjectIndexes(ctx context.Context) context.Context {
	return context.WithValue(ctx, projectIndexesKey{}, &ProjectIndexes{byOwner: map[int64]OwnerIndex{}})
}

// ProjectIndexesFrom returns the cache attached to ctx, or nil.
func ProjectIndexesFrom(ctx context.Context) *ProjectIndexes {
	c, _ := ctx.Value(projectIndexesKey{}).(*ProjectIndexes)
	return c
}

// Get returns the cached index of an owner.
func (c *ProjectIndexes) Get(ownerID int64) (OwnerIndex, bool) {
	v, ok := c.byOwner[ownerID]
	return v, ok
}

// Put caches the index of an owner.
func (c *ProjectIndexes) Put(ownerID int64, v OwnerIndex) { c.byOwner[ownerID] = v }

type sessionExtrasKey struct{}

// SessionExtra is what the overview reads of a session besides its row: the
// project fields it declares, its machine owner and Parameters, a JSON object with
// only the "level" and "rank" keys of the parameters of the action that spawned it
// (both null when none).
type SessionExtra struct {
	Input        domain.SessionProjectInput
	MachineOwner int64
	Parameters   []byte
	Found        bool
}

// SessionExtras keeps the extras loaded for sessions during one request; a
// session without a row is kept as not Found. A request runs on one goroutine.
type SessionExtras struct {
	bySession map[int64]SessionExtra
}

// WithSessionExtras returns a context under which the extras of a session are
// read at most once, however many times the overview asks for them.
func WithSessionExtras(ctx context.Context) context.Context {
	return context.WithValue(ctx, sessionExtrasKey{}, &SessionExtras{bySession: map[int64]SessionExtra{}})
}

// SessionExtrasFrom returns the cache attached to ctx, or nil.
func SessionExtrasFrom(ctx context.Context) *SessionExtras {
	c, _ := ctx.Value(sessionExtrasKey{}).(*SessionExtras)
	return c
}

// Get returns the cached extras of a session.
func (c *SessionExtras) Get(sessionID int64) (SessionExtra, bool) {
	v, ok := c.bySession[sessionID]
	return v, ok
}

// Put caches the extras of a session.
func (c *SessionExtras) Put(sessionID int64, v SessionExtra) { c.bySession[sessionID] = v }
