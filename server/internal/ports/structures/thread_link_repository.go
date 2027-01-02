package structures

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

type ThreadLinkRepository interface {
	LockThreadToLink(ctx context.Context, ownerUserID, threadID int64) error
	FindThreadToLink(ctx context.Context, ownerUserID, threadID int64) (domain.ThreadToLink, error)
	ListThreadLinkPeople(ctx context.Context, crewID, threadID int64) ([]domain.ThreadLinkPerson, error)
	FindReplacedThread(ctx context.Context, threadID int64) (domain.ReplacedThread, error)
	LinkThread(ctx context.Context, link domain.ThreadLink, now time.Time) error
	KeepThreadReaders(ctx context.Context, threadID int64, readers []domain.ThreadReader) error
}
