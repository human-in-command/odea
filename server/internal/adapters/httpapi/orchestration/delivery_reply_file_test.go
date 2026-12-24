package orchestration

import (
	"testing"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func TestDeliveryCarriesTheAnsweredFile(t *testing.T) {
	item := domain.DeliveryItem{
		Kind: "message", MessageID: 9, ThreadID: 3, ReplyTo: 7,
		ReplyFile: &domain.ReplyFile{ID: 12084, Name: "11-scene.png", ContentType: "image/png", Rank: 2, Total: 5},
	}
	got := DeliveryItemToJSON(item).Message.ReplyToFile
	want := apiv3.ReplyFile{ID: 12084, Name: "11-scene.png", ContentType: "image/png", Rank: 2, Total: 5}
	if got == nil || *got != want {
		t.Fatalf("reply_to_file = %+v, want %+v", got, want)
	}
	item.ReplyFile = nil
	if got := DeliveryItemToJSON(item).Message.ReplyToFile; got != nil {
		t.Fatalf("reply_to_file = %+v, want none", got)
	}
}
