package httpapi

import (
	"context"

	"odea/server/internal/domain"
)

// The user's project of a session, resolved in bulk: one load of the user's repositories,
// key aliases, forge host aliases and presences (`loadProjectIndex`), then
// `domain.ProjectIndex.Resolve` per session, the same cascade as the project of a thread
// participant. Sessions are often not linked to a repository (`repository_id` unset): a
// lookup on the link alone reads their projects as untagged.

// loadProjectIndex loads, once, what resolves sessions to the user's projects. Empty (no
// match) without a database or on a read error.
func (rt *Router) loadProjectIndex(ctx context.Context, userID int64) *domain.ProjectIndex {
	if rt.deps.UI == nil || userID <= 0 {
		return domain.NewProjectIndex(nil, nil, nil, nil)
	}
	return rt.deps.UI.LoadProjectIndex(ctx, userID)
}
