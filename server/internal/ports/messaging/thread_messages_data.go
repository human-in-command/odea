package messaging

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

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

type MessageSecretMetaRaw struct {
	MsgID        int64
	RecCnt       int
	GotCnt       int
	ErasedAt     *time.Time
	ErasedReason *string
	ExpiresAt    time.Time
}

type ThreadMessagesContextRepository interface {
	GetThreadTeamID(ctx context.Context, threadID int64) (*int64, error)
	ListThreadInvolvedAgentIDs(ctx context.Context, threadID int64) ([]int64, error)
	GetTeamThreadTeamName(ctx context.Context, threadID int64) (string, error)
	ListThreadSecretMeta(ctx context.Context, threadID int64) ([]MessageSecretMetaRaw, error)
	ListThreadReactionsRaw(ctx context.Context, threadID int64) ([]domain.Reaction, error)
}

type MessagePayloadDataRepository interface {
	ListSeenReplyFiles(ctx context.Context, msgIDs []int64, agentID, sessionID int64) (map[int64]domain.ReplyFile, error)
	ListMessageAttachmentsRaw(ctx context.Context, msgIDs []int64) ([]MessageAttachmentRaw, error)
	ListMessageFilesRaw(ctx context.Context, msgIDs []int64) ([]MessageFileRaw, error)
	ListMessageExtrasRaw(ctx context.Context, msgIDs []int64) ([]MessageExtraRaw, error)
	ListQuestionAnswerStates(ctx context.Context, msgIDs []int64, isOperator bool) (map[int64]*domain.QuestionAnswerState, error)
}
