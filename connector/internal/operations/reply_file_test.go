package operations

import (
	"strings"
	"testing"

	"odea/shared/apiv3"
)

func TestReadShowsTheAnsweredFile(t *testing.T) {
	m := apiv3.MessagePageItem{
		ID: 9, ThreadID: 3, Content: "this one", CreatedAt: "2026-12-03T12:00:00Z", ReplyTo: new(int64(7)),
		ReplyToFile: &apiv3.ReplyFile{ID: 12084, Name: "11-scene.png", ContentType: "image/png", Rank: 2, Total: 5},
	}
	want := `reply to #7 · image 2/5 "11-scene.png" (#12084)`
	if got := Message(m, Paris); !strings.Contains(got, want) {
		t.Fatalf("Message = %q, want %q", got, want)
	}
}
