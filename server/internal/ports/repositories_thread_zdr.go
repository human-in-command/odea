package ports

import (
	"context"

	"odea/server/internal/domain"
)

// Zero values read every open thread of the owner.
type ThreadZDRScope struct {
	ThreadID  int64
	SessionID int64
}

// Returns nil when no project of the owner works for a client under ZDR.
type ThreadZDRRepository interface {
	LoadThreadZDR(ctx context.Context, ownerUserID int64, scope ThreadZDRScope) (*domain.ThreadZDR, error)
}

type ThreadZDRNoticeRepository interface {
	ThreadZDRRepository
	ListClientZDROwners(ctx context.Context) ([]int64, error)
	ListThreadZDRNotices(ctx context.Context, threadIDs []int64) ([]domain.ThreadZDRNotice, error)
}
