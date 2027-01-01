package operations

import (
	"strings"
	"testing"
	"time"

	"odea/shared/apiv3"
)

func TestFormatDocBlockShowsTheFavorite(t *testing.T) {
	text := "Panel"
	b := &apiv3.BlockResponse{
		Type: apiv3.BlockTypeText, Version: 2, Content: &text, ModifiedAt: "2026-12-03T11:00:00Z",
		Owner: apiv3.ActorIdentity{Name: "a"},
	}
	plain := formatDocBlock("41", "2", b, time.UTC, time.Time{})
	b.Favorite = true
	marked := formatDocBlock("41", "2", b, time.UTC, time.Time{})
	if strings.Contains(strings.Join(plain, "\n"), "favorite") || marked[0] != plain[0]+" · favorite" || marked[1] != plain[1] {
		t.Fatalf("plain %q, marked %q", plain, marked)
	}
}
