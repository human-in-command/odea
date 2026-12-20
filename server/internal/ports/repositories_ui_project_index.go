package ports

import (
	"context"

	"odea/server/internal/domain"
)

// SessionProjectRow is what a session says about where it works, and who owns its machine.
type SessionProjectRow struct {
	SessionID    int64
	Input        domain.SessionProjectInput
	MachineOwner int64
}

// UIProjectIndexRepository loads what resolves sessions to a user's projects.
type UIProjectIndexRepository interface {
	// LoadProjectIndex loads the user's repositories, key aliases, forge host aliases and
	// presences. It is best effort: a part that cannot be read stays empty.
	LoadProjectIndex(ctx context.Context, userID int64) *domain.ProjectIndex
	// ListSessionProjectRows reads, for each session, the project fields it declares and its
	// machine owner. Sessions without an agent or a machine are left out.
	ListSessionProjectRows(ctx context.Context, sessionIDs []int64) ([]SessionProjectRow, error)
}
