package operations

import (
	"testing"

	"odea/connector/internal/grammar"
	"odea/connector/internal/v3fake"
	"odea/shared/apiv3"
)

func TestShareFilePostsReferenceToDestination(t *testing.T) {
	var path, body string
	ops := &Operations{raw: rawOf(v3fake.Call(t, func(method, route string, sent any) (any, error) {
		path, body = method+" "+route, jsonBody(sent)
		return apiv3.AttachmentUploadResponse{
			Attachment: apiv3.AttachmentResponse{ID: 42, Name: "a.png"},
			Message:    &apiv3.AttachmentUploadMessage{ID: 90},
		}, nil
	}))}
	out, err := ops.fileCmd(A{"target": grammar.Str("share"), "args": grammar.StrList("35", "42"), "to_thread": grammar.Int64(51)}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if path != "POST /api/v3/threads/51/attachments/shared" || body != `{"source_thread_id": 35, "attachment_id": 42}` {
		t.Fatalf("%s %s", path, body)
	}
	if want := "ok attachment #42 · a.png shared from thread 35 to thread 51 (#90)"; out.Text != want {
		t.Fatalf("text = %q", out.Text)
	}
}

func TestShareFileNeedsADestination(t *testing.T) {
	ops := &Operations{}
	if _, err := ops.fileCmd(A{"target": grammar.Str("share"), "args": grammar.StrList("35", "42")}, nil); err == nil {
		t.Fatal("share without --to-thread was accepted")
	}
}
