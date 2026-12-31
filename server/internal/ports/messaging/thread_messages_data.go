package messaging

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

// MessageAttachmentRaw holds a primary message attachment row with optional deck link.
type MessageAttachmentRaw struct {
	AttID        int64
	ThreadID     int64
	MsgID        int64
	AttName      string
	AttType      string
	SizeBytes    int64
	ContentKeyID *string
	ArchivedAt   *time.Time
	DeckID       *int64
}

// MessageFileRaw holds an ordered message file row.
type MessageFileRaw struct {
	MsgID        int64
	AttID        int64
	ThreadID     int64
	AttName      string
	AttType      string
	SizeBytes    int64
	ContentKeyID *string
	Archived     bool
}

// MessageExtraRaw holds extra metadata columns for a message page item.
type MessageExtraRaw struct {
	ID               int64
	ReplyToDefaulted bool
	EvRaw            []byte
	SecRaw           []byte
	OptRaw           []byte
	Recommended      *int
	DeletedAt        *time.Time
	DeletedBy        *string
	DeletedReason    *string
	HiddenAt         *time.Time
	HiddenBy         *string
	WithdrawnAt      *time.Time
	ForAgent         *int64
	ForSession       *int64
	EvtRaw           []byte
	Display          *string

	ConfidencesRaw    []byte
	Stakes            string
	AnswerMode        domain.QuestionAnswerMode
	Urgency           domain.QuestionUrgency
	ExpiresAt         *time.Time
	ExpiredAt         *time.Time
	IsAutomaticAnswer bool
}

// MessageSecretMetaRaw holds metadata of a secret entrusted in a thread.
type MessageSecretMetaRaw struct {
	MsgID        int64
	RecCnt       int
	GotCnt       int
	ErasedAt     *time.Time
	ErasedReason *string
	ExpiresAt    time.Time
}

// ThreadMessagesContextRepository loads thread-scoped metadata for message listings.
type ThreadMessagesContextRepository interface {
	GetThreadTeamID(ctx context.Context, threadID int64) (*int64, error)
	ListThreadInvolvedAgentIDs(ctx context.Context, threadID int64) ([]int64, error)
	GetTeamThreadTeamName(ctx context.Context, threadID int64) (string, error)
	ListThreadSecretMeta(ctx context.Context, threadID int64) ([]MessageSecretMetaRaw, error)
	ListThreadReactionsRaw(ctx context.Context, threadID int64) ([]domain.Reaction, error)
}

// MessagePayloadDataRepository loads attachment, file, and extra metadata rows by message IDs.
type MessagePayloadDataRepository interface {
	ListSeenReplyFiles(ctx context.Context, msgIDs []int64, agentID, sessionID int64) (map[int64]domain.ReplyFile, error)
	ListMessageAttachmentsRaw(ctx context.Context, msgIDs []int64) ([]MessageAttachmentRaw, error)
	ListMessageFilesRaw(ctx context.Context, msgIDs []int64) ([]MessageFileRaw, error)
	ListMessageExtrasRaw(ctx context.Context, msgIDs []int64) ([]MessageExtraRaw, error)
	ListQuestionAnswerStates(ctx context.Context, msgIDs []int64, isOperator bool) (map[int64]*domain.QuestionAnswerState, error)
}
