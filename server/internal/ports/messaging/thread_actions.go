package messaging

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

// ThreadRenameInfo holds the fields checked when authorizing a thread rename.
type ThreadRenameInfo struct {
	Goal          string
	CreatedBy     int64
	MandateHolder *int64
}

// ThreadAccessInfo holds the fields checked when updating a thread's access mode.
type ThreadAccessInfo struct {
	Scope     string
	Access    string
	State     string
	CreatedBy int64
}

// MessageHideTarget is the stored state of the message a hide/unhide call acts on.
type MessageHideTarget struct {
	Kind          string
	AuthorAgent   *int64
	AuthorSession *int64
	AuthorUserID  *int64
	DeletedAt     *time.Time
	ArchivedAt    *time.Time
	ArchivedBy    *string
	Content       string
	Summary       *string
	ReplyTo       *int64
	CreatedAt     time.Time
	AuthorName    *string
	AuthorMach    *string
}

// ThreadMetadataActionsRepository persists thread rename and access-mode updates.
type ThreadMetadataActionsRepository interface {
	GetThreadRenameInfo(ctx context.Context, threadID int64) (ThreadRenameInfo, error)
	RenameThreadSubject(ctx context.Context, threadID int64, subject string) error
	InsertThreadParitySystemMessage(ctx context.Context, th domain.ThreadSummary, content, event string, dataJSON []byte, now time.Time) int64
	GetThreadAccessInfo(ctx context.Context, threadID int64) (ThreadAccessInfo, error)
	SetThreadAccessMode(ctx context.Context, threadID int64, access string) error
}

// MessageHideRepository loads and updates message hide/unhide state.
type MessageHideRepository interface {
	LoadMessageHideTarget(ctx context.Context, threadID, messageID int64) (MessageHideTarget, error)
	SetMessageHiddenState(ctx context.Context, threadID, messageID int64, archivedAt *time.Time, archivedBy *string) error
}
