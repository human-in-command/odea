package messaging_test

import (
	"testing"

	uihttp "odea/server/internal/adapters/httpapi/ui"
	"odea/server/internal/testhttp"
)

func TestSrvThreadsMessageAndDeckThreadWireParity(t *testing.T) {
	t.Parallel()

	msgBefore := map[string]any{"message_id": int64(5913), "thread_id": int64(42)}
	msgAfter := uihttp.MessageThreadResponse{MessageID: 5913, ThreadID: 42}
	testhttp.AssertSameJSONValue(t, "message_thread", msgBefore, msgAfter)
	if b, a := testhttp.WireBytes(t, msgBefore), testhttp.WireBytes(t, msgAfter); b != a {
		t.Errorf("message_thread wire bytes mismatch:\nbefore: %s\n after: %s", b, a)
	}

	deckBefore := map[string]any{"deck_id": int64(99), "thread_id": int64(17)}
	deckAfter := uihttp.DeckThreadResponse{DeckID: 99, ThreadID: 17}
	testhttp.AssertSameJSONValue(t, "deck_thread", deckBefore, deckAfter)
	if b, a := testhttp.WireBytes(t, deckBefore), testhttp.WireBytes(t, deckAfter); b != a {
		t.Errorf("deck_thread wire bytes mismatch:\nbefore: %s\n after: %s", b, a)
	}
}
