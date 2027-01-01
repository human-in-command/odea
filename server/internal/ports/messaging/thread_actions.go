package messaging

import (
	"context"
	"time"
)

type ThreadRenameInfo struct {
	Goal          string
	CreatedBy     int64
	MandateHolder *int64
}

type ThreadAccessInfo struct {
	Scope     string
	Access    string
	State     string
	CreatedBy int64
}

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

type ThreadMetadataActionsRepository interface {
	GetThreadRenameInfo(ctx context.Context, threadID int64) (ThreadRenameInfo, error)
	RenameThreadSubject(ctx context.Context, threadID int64, subject string) error
	GetThreadAccessInfo(ctx context.Context, threadID int64) (ThreadAccessInfo, error)
	SetThreadAccessMode(ctx context.Context, threadID int64, access string) error
}

type MessageHideRepository interface {
	LoadMessageHideTarget(ctx context.Context, threadID, messageID int64) (MessageHideTarget, error)
	SetMessageHiddenState(ctx context.Context, threadID, messageID int64, archivedAt *time.Time, archivedBy *string) error
}
