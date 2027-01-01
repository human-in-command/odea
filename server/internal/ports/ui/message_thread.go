package ui

import "context"

type UIMessageThreadRepository interface {
	ResolveVisibleMessageThread(ctx context.Context, messageID, viewerUserID int64) (threadID int64, err error)
	ResolveVisibleDeckThread(ctx context.Context, deckID, viewerUserID int64) (threadID int64, err error)
}
