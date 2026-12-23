package ui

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
	// presences. A failed read returns its error with an empty index: a caller must not take
	// that index for the user's real projects.
	LoadProjectIndex(ctx context.Context, userID int64) (*domain.ProjectIndex, error)
	// ListSessionProjectRows reads, for each session, the project fields it declares and its
	// machine owner. Sessions without an agent or a machine are left out.
	ListSessionProjectRows(ctx context.Context, sessionIDs []int64) ([]SessionProjectRow, error)
}
