package content

import (
	"context"
	"encoding/json"
	"time"

	"odea/server/internal/domain"
)

// GatewayMessageRow pairs a projected guest gateway message with its system
// event metadata so the service layer can filter other guests' lifecycle lines
// while still advancing the pagination cursor.
type GatewayMessageRow struct {
	Message   domain.GatewayMessage
	Event     string
	EventData json.RawMessage
	// The stored references of the message; the service decides what the guest
	// reads of them.
	AuthorAgentID          int64
	ViewingDoc             *int64
	AttachmentThreadID     int64
	AttachmentID           int64
	AttachmentContentType  string
	AttachmentName         string
	AttachmentContentKeyID *string
	// ReplyTarget is the message replied to, nil when there is none or it is
	// deleted, archived, or older than what the guest was given.
	ReplyTarget *GatewayReplyTarget
}

// GatewayReplyTarget is what tells whether a guest reads a replied-to message.
type GatewayReplyTarget struct {
	ID        int64
	Kind      string
	Event     string
	EventData json.RawMessage
}

// GatewayProposalRepository manages agent-requested gateway proposals.
type GatewayProposalRepository interface {
	CreateGatewayProposal(ctx context.Context, p domain.GatewayProposal, now time.Time) (domain.GatewayProposal, error)
	// GetGatewayProposal locks the row for the surrounding transaction.
	GetGatewayProposal(ctx context.Context, id int64) (domain.GatewayProposal, error)
	DecideGatewayProposal(ctx context.Context, id int64, state, reason string, gatewayID *int64, decidedBy *int64, now time.Time) error
}

// GatewayMessageRepository handles guest-scoped thread message projections and
// guest ask requests.
type GatewayMessageRepository interface {
	GatewayReplyTargetReadable(ctx context.Context, threadID, messageID int64, sinceMsgID *int64) (bool, error)
	ListGatewayMessages(ctx context.Context, threadID int64, sinceMsgID *int64, afterID int64, limit int) ([]GatewayMessageRow, error)
	GatewayFileInReadableMessage(ctx context.Context, threadID, attID int64, sinceMsgID *int64) (bool, error)
	ListGatewayFileDeckIDs(ctx context.Context, threadID, attID int64) ([]int64, error)
	// ResolveThreadHumanAgentIDs returns the human agent IDs that should receive a gateway ask request on threadID.
	ResolveThreadHumanAgentIDs(ctx context.Context, thread domain.ThreadSummary, now time.Time) ([]int64, error)
	// AppendThreadRequest inserts a structured request message and its recipient statuses.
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
