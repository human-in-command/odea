package content

import (
	"context"
	"encoding/json"
	"time"

	"odea/server/internal/domain"
)

// The service filters other guests' lifecycle lines out, but still advances the pagination cursor past them.
type GatewayMessageRow struct {
	Message       domain.GatewayMessage
	Event         string
	EventData     json.RawMessage
	AuthorAgentID int64
	ViewingDoc    *int64
	Attachments   []GatewayMessageFile
	// Nil also when the message is deleted, archived, or older than what the guest was given.
	ReplyTarget *GatewayReplyTarget
}

type GatewayReplyTarget struct {
	ID        int64
	Kind      string
	Event     string
	EventData json.RawMessage
}

type GatewayProposalRepository interface {
	CreateGatewayProposal(ctx context.Context, p domain.GatewayProposal, now time.Time) (domain.GatewayProposal, error)
	// Locks the row: call inside the surrounding transaction.
	GetGatewayProposal(ctx context.Context, id int64) (domain.GatewayProposal, error)
	DecideGatewayProposal(ctx context.Context, id int64, state, reason string, gatewayID *int64, decidedBy *int64, now time.Time) error
}

type GatewayMessageRepository interface {
	GatewayReplyTargetReadable(ctx context.Context, threadID, messageID int64, sinceMsgID *int64) (bool, error)
	ListGatewayMessages(ctx context.Context, threadID int64, sinceMsgID *int64, afterID int64, limit int) ([]GatewayMessageRow, error)
	GatewayFileInReadableMessage(ctx context.Context, threadID, attID int64, sinceMsgID *int64) (bool, error)
	ListGatewayFileDeckIDs(ctx context.Context, threadID, attID int64) ([]int64, error)
	ResolveThreadHumanAgentIDs(ctx context.Context, thread domain.ThreadSummary, now time.Time) ([]int64, error)
	AppendThreadRequest(
		ctx context.Context,
		thread domain.ThreadSummary,
		authorAgentID int64,
		content string,
		summary string,
		optionsJSON []byte,
		recommended *int,
		recipientAgentIDs []int64,
		now time.Time,
	) (int64, error)
}
