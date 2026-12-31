package memory

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

type ThreadContent interface {
	// It only succeeds for an access that gives content, and it never moves a read receipt.
	AuthorizeThreadContent(ctx context.Context, actor domain.Actor, threadID int64) (domain.Thread, domain.ThreadReadAccess, error)
}

// It only reads: no method writes anything.
// readsFrom is the first message id the caller may read; the caller is admitted to the thread before any of these is called.
type RecallSource interface {
	OpenCards(ctx context.Context, threadID, readsFrom int64) ([]int64, error)
	WaitingRequests(ctx context.Context, actor domain.Actor, threadID, readsFrom int64) ([]domain.OpenRequestResume, error)
	// A human is never shown a document not handed to them.
	PinnedDocuments(ctx context.Context, actor domain.Actor, threadID int64) ([]domain.MemoryPinnedDocument, error)
	// Without system, hidden, deleted or withdrawn ones; authors as viewerUserID may read them.
	LatestMessages(ctx context.Context, viewerUserID, threadID, readsFrom int64, limit int) ([]domain.MemoryRecallMessage, error)
	SuccessorNoteDeposit(ctx context.Context, sessionID int64) (*time.Time, error)
}
