package content

import (
	"strings"
	"testing"

	"odea/server/internal/domain"
)

func TestFeedbackSummariesTellTheFavorite(t *testing.T) {
	text := "Second variant"
	blocks := []domain.Block{{ID: 4, Type: "text", Content: &text, Favorite: true}}
	short, detail := BuildFeedbackSummaries(domain.Deck{FavoritesRemoved: 1}, blocks, nil, false)
	if short != "1 favorite" {
		t.Errorf("short = %q", short)
	}
	for _, want := range []string{"- **Favorites** (one per section):\n  - `#4` \"Second variant\"", "1 favorite mark removed since the last send."} {
		if !strings.Contains(detail, want) {
			t.Errorf("detail misses %q:\n%s", want, detail)
		}
	}
	blocks[0].Favorite = false
	if short, detail := BuildFeedbackSummaries(domain.Deck{}, blocks, nil, false); short != "" || detail != "" {
		t.Errorf("without a favorite: %q %q", short, detail)
	}
}
