package memory

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

// ThreadContent admits an actor to the content of a thread.
type ThreadContent interface {
	// AuthorizeThreadContent returns the thread and the actor's access to it,
	// or the refusal of the thread reads. It only succeeds for an access that
	// gives content, and it never moves a read receipt.
	AuthorizeThreadContent(ctx context.Context, actor domain.Actor, threadID int64) (domain.Thread, domain.ThreadReadAccess, error)
}

// RecallSource reads what a recall shows besides the decisions. It only reads:
// no method writes anything. readsFrom is the first message id the caller may
// read; the caller is admitted to the thread before any of these is called.
type RecallSource interface {
	// OpenCards returns the cards of the thread still waiting for a human.
	OpenCards(ctx context.Context, threadID, readsFrom int64) ([]int64, error)
	// WaitingRequests returns the requests of the thread waiting for actor, whole.
	WaitingRequests(ctx context.Context, actor domain.Actor, threadID, readsFrom int64) ([]domain.OpenRequestResume, error)
	// PinnedDocuments returns the pinned documents of the thread that actor may
	// see: a human is not shown a document never handed to them.
	PinnedDocuments(ctx context.Context, actor domain.Actor, threadID int64) ([]domain.MemoryPinnedDocument, error)
	// LatestMessages returns at most limit messages, newest first, without
	// system, hidden, deleted or withdrawn ones. Authors are named as
	// viewerUserID may read them.
	LatestMessages(ctx context.Context, viewerUserID, threadID, readsFrom int64, limit int) ([]domain.MemoryRecallMessage, error)
	// SuccessorNoteDeposit returns the deposit time of the handoff note the
	// session took over from, or nil when it took over from none.
	SuccessorNoteDeposit(ctx context.Context, sessionID int64) (*time.Time, error)
}
