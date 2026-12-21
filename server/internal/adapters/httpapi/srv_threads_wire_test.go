package httpapi

import (
	"testing"

	uihttp "odea/server/internal/adapters/httpapi/ui"
)

func TestSrvThreadsMessageAndDeckThreadWireParity(t *testing.T) {
	t.Parallel()

	msgBefore := map[string]any{"message_id": int64(5913), "thread_id": int64(42)}
	msgAfter := uihttp.MessageThreadResponse{MessageID: 5913, ThreadID: 42}
	assertSameJSONValue(t, "message_thread", msgBefore, msgAfter)
	if b, a := wireBytes(t, msgBefore), wireBytes(t, msgAfter); b != a {
		t.Errorf("message_thread wire bytes mismatch:\nbefore: %s\n after: %s", b, a)
	}

	deckBefore := map[string]any{"deck_id": int64(99), "thread_id": int64(17)}
	deckAfter := uihttp.DeckThreadResponse{DeckID: 99, ThreadID: 17}
	assertSameJSONValue(t, "deck_thread", deckBefore, deckAfter)
	if b, a := wireBytes(t, deckBefore), wireBytes(t, deckAfter); b != a {
		t.Errorf("deck_thread wire bytes mismatch:\nbefore: %s\n after: %s", b, a)
	}
}
