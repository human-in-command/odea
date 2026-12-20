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

// sessionProjectColumnsSQL / sessionProjectJoinsSQL select, for a session `s`, what
// `scanSessionProject` reads.
const sessionProjectColumnsSQL = `
	s.repository_id, COALESCE(s.repo_remote, ''), COALESCE(s.repo_root, ''), COALESCE(s.cwd, ''),
	COALESCE(spa.repo, ''), spa.machine_id, spm.owner_user_id`

const sessionProjectJoinsSQL = `
	JOIN agents spa ON spa.id = s.agent_id
	JOIN machines spm ON spm.id = spa.machine_id`

// sessionProjectRow is what a session says about where it works, and who owns its machine.
type sessionProjectRow struct {
	in           domain.SessionProjectInput
	machineOwner int64
}

func (sp *sessionProjectRow) dest() []any {
	return []any{&sp.in.RepositoryID, &sp.in.Remote, &sp.in.RepoRoot, &sp.in.CWD, &sp.in.AgentRepo,
		&sp.in.MachineID, &sp.machineOwner}
}

// resolve gives the user's project of the session. On another user's machine (a teammate's
// session in a shared thread) only the linked repository counts, and only if it is the
// user's: nothing is inferred from a foreign working copy.
func (sp *sessionProjectRow) resolve(userID int64, idx *domain.ProjectIndex) (domain.ProjectIndexRepo, bool) {
	in := sp.in
	if sp.machineOwner != userID {
		in = domain.SessionProjectInput{RepositoryID: in.RepositoryID}
	}
	return idx.Resolve(in)
}

// loadProjectIndex loads, once, what resolves sessions to the user's projects. Empty (no
// match) without a database or on a read error.
func (rt *Router) loadProjectIndex(ctx context.Context, userID int64) *domain.ProjectIndex {
	if rt.deps.UI == nil || userID <= 0 {
		return domain.NewProjectIndex(nil, nil, nil, nil)
	}
	return rt.deps.UI.LoadProjectIndex(ctx, userID)
}
