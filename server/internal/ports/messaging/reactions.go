package messaging

import (
	"context"

	"odea/server/internal/domain"
)

// ReactionRepository manages message reactions.
type ReactionRepository interface {
	AddReaction(ctx context.Context, r domain.Reaction) (domain.Reaction, bool, error)
	RemoveReaction(ctx context.Context, messageID int64, userID *int64, sessionID *int64, emoji string) (bool, error)
	ListReactionsByMessages(ctx context.Context, messageIDs []int64) (map[int64][]domain.Reaction, error)
	DoneSessionChain(ctx context.Context, sessionID int64) ([]domain.SessionChainLink, error)
}
