package content

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

// DocumentRepository manages durable thread documents.
type DocumentRepository interface {
	CreateDocument(ctx context.Context, doc domain.Document, pinned bool, actorLabel string, now time.Time) (domain.Document, error)
	GetDocument(ctx context.Context, threadID, docID int64) (domain.Document, error)
	ListDocuments(ctx context.Context, threadID int64, includeArchived bool, limit int) ([]domain.Document, error)
	// ListDocumentHeads is ListDocuments without the text of the documents.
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
	// SetDocumentArchived writes the archive markers of a document; nil
	// timestamp and author restore it.
	SetDocumentArchived(ctx context.Context, threadID, docID int64, archivedAt *time.Time, archivedBy *string) error
}
