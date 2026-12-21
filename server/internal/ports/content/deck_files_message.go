package content

import (
	"context"
	"time"
)

// DeckFileMessageRepository handles locking, checking, and updating
// grouped thread messages when files are deposited into a review deck.
type DeckFileMessageRepository interface {
	LockLastDeckFileMessage(ctx context.Context, threadID, causedByAgent, deckID int64) (id int64, rawEventData []byte, createdAt time.Time, found bool, err error)
	HasInterveningThreadMessage(ctx context.Context, threadID, afterID int64) (bool, error)
	UpdateGroupedDeckFileMessage(ctx context.Context, messageID int64, content string, eventData []byte) error
}
