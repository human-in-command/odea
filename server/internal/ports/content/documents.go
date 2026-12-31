package content

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

type DocumentRepository interface {
	CreateDocument(ctx context.Context, doc domain.Document, pinned bool, actorLabel string, now time.Time) (domain.Document, error)
	GetDocument(ctx context.Context, threadID, docID int64) (domain.Document, error)
	ListDocuments(ctx context.Context, threadID int64, includeArchived bool, limit int) ([]domain.Document, error)
	ListDocumentHeads(ctx context.Context, threadID int64, includeArchived bool, limit int) ([]domain.Document, error)
	UpdateDocumentVersion(
		ctx context.Context,
		threadID, docID int64,
		title, content string,
		pinned *bool,
		actorAgentID int64,
		actorSessionID *int64,
		actorLabel string,
		now time.Time,
	) (domain.Document, error)
	// nil timestamp and author restore the document.
	SetDocumentArchived(ctx context.Context, threadID, docID int64, archivedAt *time.Time, archivedBy *string) error
}
