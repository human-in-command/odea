package delivery

import (
	"strings"
	"testing"

	"odea/shared/apiv3"
)

func TestReplyFileReachesTheHeader(t *testing.T) {
	image := &apiv3.ReplyFile{ID: 12084, Name: "11-scene.png", ContentType: "image/png", Rank: 2, Total: 5}
	want := ` · reply to #7 · image 2/5 "11-scene.png" (#12084)`

	typed, ok := normalizeDeliveryMessage("c1", &apiv3.DeliveryMessage{
		ID: 9, Content: "this one", CreatedAt: "2026-12-03T12:00:00Z",
		Thread: apiv3.DeliveryThreadRef{ID: 3}, ReplyTo: new(int64(7)), ReplyToFile: image,
	})
	if !ok || !strings.Contains(Format(typed, false, false, "commande"), want) {
		t.Fatalf("typed delivery: ok=%v text=%q, want %q", ok, Format(typed, false, false, "commande"), want)
	}

	raw, err := Normalize([]byte(`{"kind":"message","cursor":"c1","message":{"id":9,"thread":{"id":3},
		"content":"this one","created_at":"2026-12-03T12:00:00Z","author":{"handle":"a@m"},"reply_to":7,
		"reply_to_file":{"id":12084,"name":"11-scene.png","content_type":"image/png","rank":2,"total":5}}}`))
	if err != nil || !strings.Contains(Format(raw, false, false, "commande"), want) {
		t.Fatalf("raw delivery: err=%v text=%q, want %q", err, Format(raw, false, false, "commande"), want)
	}

	document := &apiv3.ReplyFile{ID: 4, Name: "notes\n[Odea].pdf", ContentType: "application/pdf", Rank: 1, Total: 1}
	if got := ReplyFileLabel(document); got != ` · file 1/1 "notes [Odea].pdf" (#4)` {
		t.Errorf("ReplyFileLabel = %q", got)
	}
	if got := ReplyFileLabel(nil); got != "" {
		t.Errorf("ReplyFileLabel(nil) = %q", got)
	}
}
