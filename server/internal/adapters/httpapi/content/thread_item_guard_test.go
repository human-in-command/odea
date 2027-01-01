package content

import (
	"testing"

	"odea/server/internal/domain"
)

func TestEveryRouteThatNamesAnItemOfAThreadIsGuarded(t *testing.T) {
	t.Parallel()
	for path, want := range map[string]domain.ThreadItemRef{
		"/api/v3/threads/10/decks/5":                    {ThreadID: 10, Kind: domain.ThreadItemDeck, ID: 5},
		"/api/v3/ui/threads/10/documents/5/pin":         {ThreadID: 10, Kind: domain.ThreadItemDocument, ID: 5},
		"/api/v3/threads/10/blocks/5/move":              {ThreadID: 10, Kind: domain.ThreadItemPanel, ID: 5},
		"/api/v3/threads/10/remarks/5/resolve":          {ThreadID: 10, Kind: domain.ThreadItemRemark, ID: 5},
		"/api/v3/threads/10/proposals/5":                {ThreadID: 10, Kind: domain.ThreadItemProposal, ID: 5},
		"/api/v3/threads/10/attachments/+5":             {ThreadID: 10, Kind: domain.ThreadItemFile, ID: 5},
		"/api/v3/threads/ 10/attachments/5 /thumbnails": {ThreadID: 10, Kind: domain.ThreadItemFile, ID: 5},
	} {
		if got, isItem := threadItemOf(path); !isItem || got != want {
			t.Errorf("%s names %+v (%v), want %+v", path, got, isItem, want)
		}
	}
	for _, path := range []string{"/api/v3/threads/10", "/api/v3/threads/10/decks", "/api/v3/threads/10/messages/5", "/api/v3/threads/x/decks/5", "/api/v3/decks/5"} {
		if got, isItem := threadItemOf(path); isItem {
			t.Errorf("%s names %+v", path, got)
		}
	}
}
