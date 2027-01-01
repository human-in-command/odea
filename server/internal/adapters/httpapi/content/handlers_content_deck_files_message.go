package content

import (
	"time"

	contentapp "odea/server/internal/app/content"
	"odea/server/internal/domain"
)

// DeckFileGroupInput is what a file addition says about itself when it is
// folded into the previous message.
type DeckFileGroupInput struct {
	By       string
	WhoName  string
	Title    string
	DeckID   int64
	ThreadID int64
	BlockID  int64
}

func DeckFilesEvent(in DeckFileGroupInput, blocks []int64, count int, now time.Time) domain.DocumentEvent {
	return contentapp.DeckFilesEvent(contentapp.DeckFileGroupInput{
		By:       in.By,
		WhoName:  in.WhoName,
		Title:    in.Title,
		DeckID:   in.DeckID,
		ThreadID: in.ThreadID,
		BlockID:  in.BlockID,
	}, blocks, count, now)
}

func groupDeckFileEvent(rawEventData []byte, createdAt, now time.Time, in DeckFileGroupInput) ([]byte, int, bool, error) {
	return contentapp.GroupDeckFileEvent(rawEventData, createdAt, now, contentapp.DeckFileGroupInput{
		By:       in.By,
		WhoName:  in.WhoName,
		Title:    in.Title,
		DeckID:   in.DeckID,
		ThreadID: in.ThreadID,
		BlockID:  in.BlockID,
	})
}
