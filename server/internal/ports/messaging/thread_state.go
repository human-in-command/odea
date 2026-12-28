package messaging

import "context"

type ThreadStateRepository interface {
	ListPendingRequestRecipients(ctx context.Context, threadID int64) ([]PendingRecipientRow, error)
	GetPendingEntryRequest(ctx context.Context, requestID int64) (EntryRequestRow, error)
	IsAgentThreadParticipant(ctx context.Context, threadID, agentID int64) (bool, error)
	OpenThreadToTeam(ctx context.Context, threadID int64) error
}
