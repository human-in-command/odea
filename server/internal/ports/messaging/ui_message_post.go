package messaging

import "context"

// UIMessagePostRepository resolves references and recipients for human UI posts.
type UIMessagePostRepository interface {
	DocumentInThreadExists(ctx context.Context, docID, threadID int64) (bool, error)
	MessageInThreadExists(ctx context.Context, messageID, threadID int64) (bool, error)
	FindThreadParticipantByAgent(ctx context.Context, threadID, agentID int64) (agentIDOut int64, sessionID *int64, err error)
	FindThreadParticipantByAvailability(ctx context.Context, threadID, availabilityID, teamID int64) (agentIDOut int64, sessionID *int64, err error)
	FindSessionRecipient(ctx context.Context, code string, platformAdmin bool, viewerUserID int64) (agentID, sessionID int64, err error)
	FindAgentRecipient(ctx context.Context, agentName, machineName string, platformAdmin bool, viewerUserID int64) (agentID int64, err error)
	GetUserDisplayName(ctx context.Context, userID int64) (string, error)
}
