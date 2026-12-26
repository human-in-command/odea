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

func ProjectIndexesFrom(ctx context.Context) *ProjectIndexes {
	c, _ := ctx.Value(projectIndexesKey{}).(*ProjectIndexes)
	return c
}

func (c *ProjectIndexes) Get(ownerID int64) (OwnerIndex, bool) {
	v, ok := c.byOwner[ownerID]
	return v, ok
}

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

func SessionExtrasFrom(ctx context.Context) *SessionExtras {
	c, _ := ctx.Value(sessionExtrasKey{}).(*SessionExtras)
	return c
}

func (c *SessionExtras) Get(sessionID int64) (SessionExtra, bool) {
	v, ok := c.bySession[sessionID]
	return v, ok
}

func (c *SessionExtras) Put(sessionID int64, v SessionExtra) { c.bySession[sessionID] = v }

type userTeamsKey struct{}

type UserTeams struct {
	byUser map[int64][]int64
}

func WithUserTeams(ctx context.Context) context.Context {
	return context.WithValue(ctx, userTeamsKey{}, &UserTeams{byUser: map[int64][]int64{}})
}

func UserTeamsFrom(ctx context.Context) *UserTeams {
	c, _ := ctx.Value(userTeamsKey{}).(*UserTeams)
	return c
}

func (c *UserTeams) Get(userID int64) ([]int64, bool) {
	v, ok := c.byUser[userID]
	return v, ok
}

func (c *UserTeams) Put(userID int64, teamIDs []int64) {
	cp := make([]int64, len(teamIDs))
	copy(cp, teamIDs)
	c.byUser[userID] = cp
}

type publicNamesKey struct{}

type publicNameHint struct{ agentID, sessionID int64 }

type PublicNames struct {
	byKey map[publicNameHint]domain.PublicAgentName
	known map[publicNameHint]bool
}

func WithPublicNames(ctx context.Context) context.Context {
	return context.WithValue(ctx, publicNamesKey{}, &PublicNames{
		byKey: map[publicNameHint]domain.PublicAgentName{},
		known: map[publicNameHint]bool{},
	})
}

func PublicNamesFrom(ctx context.Context) *PublicNames {
	c, _ := ctx.Value(publicNamesKey{}).(*PublicNames)
	return c
}

func (c *PublicNames) ResolveWithCache(
	agentIDs []int64,
	sessionByAgent map[int64]int64,
	resolve func(ids []int64, sessions map[int64]int64) map[int64]domain.PublicAgentName,
) map[int64]domain.PublicAgentName {
	out := make(map[int64]domain.PublicAgentName, len(agentIDs))
	var missing []int64
	var missingSessions map[int64]int64
	var seenMissing map[publicNameHint]struct{}
	for _, id := range agentIDs {
		hint := publicNameHint{agentID: id, sessionID: sessionByAgent[id]}
		if !c.known[hint] {
			if seenMissing == nil {
				seenMissing = make(map[publicNameHint]struct{}, len(agentIDs))
			}
			if _, dup := seenMissing[hint]; dup {
				continue
			}
			seenMissing[hint] = struct{}{}
			missing = append(missing, id)
			if sid, ok := sessionByAgent[id]; ok {
				if missingSessions == nil {
					missingSessions = make(map[int64]int64)
				}
				missingSessions[id] = sid
			}
			continue
		}
		if name, ok := c.byKey[hint]; ok {
			out[id] = name
		}
	}
	if len(missing) == 0 {
		return out
	}
	for id, name := range resolve(missing, missingSessions) {
		out[id] = name
	}
	for _, id := range missing {
		hint := publicNameHint{agentID: id, sessionID: sessionByAgent[id]}
		c.known[hint] = true
		if name, ok := out[id]; ok {
			c.byKey[hint] = name
		}
	}
	return out
}
