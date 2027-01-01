package ui

import (
	"context"

	"odea/server/internal/domain"
)

type SessionProjectRow struct {
	SessionID    int64
	Input        domain.SessionProjectInput
	MachineOwner int64
}

type UIProjectIndexRepository interface {
	// On error the index is empty: a caller must not take it for the user's real projects.
	LoadProjectIndex(ctx context.Context, userID int64) (*domain.ProjectIndex, error)
	ListSessionProjectRows(ctx context.Context, sessionIDs []int64) ([]SessionProjectRow, error)
}
