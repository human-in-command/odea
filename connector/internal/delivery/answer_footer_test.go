package delivery

import (
	"strings"
	"testing"

	"odea/shared/apiv3"
)

func TestAnswerLineAsksWhatTheAuthorDoes(t *testing.T) {
	t.Parallel()
	answered := Message{Kind: "message", ID: "5", Thread: "12", Author: "Odea", Content: "Alice sent feedback", System: true, CarriesAnswer: true}
	got := Format(answered, false, true, "commande")
	if strings.Contains(got, NoReply) || !strings.Contains(got, "Say in the thread what you do with it: odea write 12") {
		t.Errorf("answer line:\n%s", got)
	}
	answered.CarriesAnswer = false
	if got := Format(answered, false, true, "commande"); !strings.Contains(got, NoReply) {
		t.Errorf("other system line:\n%s", got)
	}
}

func TestCarriesAnswerSurvivesBothDecoders(t *testing.T) {
	t.Parallel()
	const want = "Say in the thread what you do with it: odea write 12"
	typed, ok := NormalizeDeliveryItem(apiv3.DeliveryItem{Kind: apiv3.DeliveryItemKindMessage, Cursor: "c1", Message: &apiv3.DeliveryMessage{
		ID: 5, Kind: apiv3.MessageKindSystem, Content: "Alice sent feedback", CreatedAt: "2026-12-03T12:00:00Z",
		Thread: apiv3.DeliveryThreadRef{ID: 12}, CarriesAnswer: new(true),
	}})
	if got := Format(typed, false, true, "commande"); !ok || !strings.Contains(got, want) {
		t.Errorf("typed delivery: ok=%v\n%s", ok, got)
	}
	raw, err := Normalize([]byte(`{"kind":"message","cursor":"c1","message":{"id":5,"kind":"system","thread":{"id":12},
		"content":"Alice sent feedback","created_at":"2026-12-03T12:00:00Z","carries_answer":true}}`))
	if got := Format(raw, false, true, "commande"); err != nil || !strings.Contains(got, want) {
		t.Errorf("raw delivery: err=%v\n%s", err, got)
	}
}
