package ports

import "context"

// UIMessageThreadRepository resolves message and document references to
// threads visible to an interface operator.
type UIMessageThreadRepository interface {
	ResolveVisibleMessageThread(ctx context.Context, messageID, viewerUserID int64) (threadID int64, err error)
	ResolveVisibleDeckThread(ctx context.Context, deckID, viewerUserID int64) (threadID int64, err error)
}
