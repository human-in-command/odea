package delivery

import (
	"strings"
	"testing"

	"odea/shared/apiv3"
)

func TestAnswerProgressSurvivesBothDecoders(t *testing.T) {
	t.Parallel()
	typed, ok := NormalizeDeliveryItem(apiv3.DeliveryItem{Kind: apiv3.DeliveryItemKindMessage, Cursor: "c1", Message: &apiv3.DeliveryMessage{
		ID: 5, Kind: apiv3.MessageKindMessage, Content: "yes", CreatedAt: "2026-12-03T12:00:00Z",
		Thread: apiv3.DeliveryThreadRef{ID: 12}, ReplyTo: new(int64(4)), AnsweredRequest: new(true),
		AnswerProgress: &apiv3.DeliveryAnswerProgress{AnsweredCount: 1, ExpectedCount: 2, Missing: []string{"@b@odea"}},
	}})
	const waiting = "card answered: 1/2, waiting for @b@odea"
	if got := Format(typed, false, true, "commande"); !ok || !strings.Contains(got, waiting) {
		t.Errorf("typed delivery: ok=%v\n%s", ok, got)
	}
	raw, err := Normalize([]byte(`{"kind":"message","cursor":"c1","message":{"id":5,"kind":"message","thread":{"id":12},
		"content":"yes","created_at":"2026-12-03T12:00:00Z","reply_to":4,"answered_request":true,
		"answer_progress":{"answered_count":2,"expected_count":2}}}`))
	if got := Format(raw, false, true, "commande"); err != nil || !strings.Contains(got, "card answered: 2/2, all answers in") {
		t.Errorf("raw delivery: err=%v\n%s", err, got)
	}
}
