package ui

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

type EraseDocumentParams struct {
	Thread       domain.ThreadSummary
	DocID        int64
	HumanAgentID int64
	Signer       string
	Reason       string
	Now          time.Time
}

type ErasedAttachedNotice struct {
	ThreadID  int64
	MessageID int64
}

type EraseDocumentResult struct {
	Title           string
	AttachedNotices []ErasedAttachedNotice
}

type EraseAttachmentRow struct {
	Name         string
	ContentKeyID *string
	ObjectKey    string
	MessageID    *int64
	SHA256Hex    string
}

type MarkAttachmentErasedParams struct {
	ThreadID     int64
	AttachmentID int64
	MessageID    *int64
	Signer       string
	Reason       string
	Now          time.Time
	BeforeCommit func(ctx context.Context) error
}

type EraseMessageParams struct {
	ThreadID  int64
	MessageID int64
	Signer    string
	Reason    string
	Now       time.Time
}

type EraseMessageResult struct {
	ID             int64
	ThreadID       int64
	Kind           string
	ReplyTo        *int64
	CreatedAt      time.Time
	DeletedAt      *time.Time
	DeletedBy      *string
	DeletedReason  *string
	Hidden         bool
	HiddenAt       *time.Time
	HiddenBy       *string
	AlreadyDeleted bool
}

type UIEraseRepository interface {
	FindParticipatingHumanForErase(ctx context.Context, threadID, userID int64) (agentID int64, signer string, err error)
	EraseDocumentTx(ctx context.Context, p EraseDocumentParams) (EraseDocumentResult, error)
	LoadAttachmentForErase(ctx context.Context, threadID, attachmentID int64) (EraseAttachmentRow, error)
	MarkAttachmentErasedTx(ctx context.Context, p MarkAttachmentErasedParams) error
	EraseMessageTx(ctx context.Context, p EraseMessageParams) (EraseMessageResult, error)
}
