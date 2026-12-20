package httpapi

import (
	"time"

	"odea/server/internal/app"
	"odea/server/internal/domain"
)

// deckFileGroupInput is what a file addition says about itself when it is
// folded into the previous message.
type deckFileGroupInput struct {
	by       string
	whoName  string
	title    string
	deckID   int64
	threadID int64
	blockID  int64
}

func deckFilesEvent(in deckFileGroupInput, blocks []int64, count int, now time.Time) domain.DocumentEvent {
	return app.DeckFilesEvent(app.DeckFileGroupInput{
		By:       in.by,
		WhoName:  in.whoName,
		Title:    in.title,
		DeckID:   in.deckID,
		ThreadID: in.threadID,
		BlockID:  in.blockID,
	}, blocks, count, now)
}

// groupDeckFileEvent folds one more file into the event data of the previous
// file message, when that message holds a file count, was last touched within
// the grouping window and not in the future.
func groupDeckFileEvent(rawEventData []byte, createdAt, now time.Time, in deckFileGroupInput) ([]byte, int, bool, error) {
	return app.GroupDeckFileEvent(rawEventData, createdAt, now, app.DeckFileGroupInput{
		By:       in.by,
		WhoName:  in.whoName,
		Title:    in.title,
		DeckID:   in.deckID,
		ThreadID: in.threadID,
		BlockID:  in.blockID,
	})
}
