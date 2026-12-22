package contract_test

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
	"unicode/utf8"
)

// TestB5MemoryRecall verifies the recall of a thread: under the size cap, no
// system line, no read receipt moved, refused outside the thread.
func TestB5MemoryRecall(t *testing.T) {
	c := newContractClient(t)
	alice := c.declareSession(t, "gemini", uniqueName("b5-alice"), "agora", "author")
	bob := c.declareSession(t, "codex", uniqueName("b5-bob"), "agora", "reviewer")
	eve := c.declareSession(t, "claude-code", uniqueName("b5-eve"), "agora", "observer")

	rOpen := c.do(t, http.MethodPost, "/api/v3/threads", c.authSession(alice.IDStr),
		withJSON(t, map[string]any{
			"subject":      uniqueName("B5 recall thread"),
			"goal":         "Verify the recall contract",
			"participants": []string{bob.Ref()},
		}))
	rOpen.RequireStatus(t, http.StatusCreated)
	threadID := mustInt64(t, rOpen.JSONMap(t), "id")
	messages := fmt.Sprintf("/api/v3/threads/%d/messages", threadID)
	recall := fmt.Sprintf("/api/v3/threads/%d/recall", threadID)

	for i := range 8 {
		c.do(t, http.MethodPost, messages, c.authSession(alice.IDStr),
			withJSON(t, map[string]any{"content": fmt.Sprintf("b5 message %d %s", i, strings.Repeat("long ", 500))})).
			RequireStatus(t, http.StatusCreated)
	}

	rRecall := c.do(t, http.MethodGet, recall, c.authSession(bob.IDStr))
	rRecall.RequireStatus(t, http.StatusOK)
	text := mustString(t, rRecall.JSONMap(t), "text")
	if n := utf8.RuneCountInString(text); n > 8000 {
		t.Fatalf("recall of %d characters", n)
	}
	if !strings.Contains(text, "b5 message 7") || strings.Contains(text, "b5 message 0") {
		t.Fatalf("recall must show the latest messages only:\n%s", text)
	}

	// Bob has read nothing yet: a read without cursor still starts before the
	// first message.
	rRead := c.do(t, http.MethodGet, messages, c.authSession(bob.IDStr))
	rRead.RequireStatus(t, http.StatusOK)
	if !strings.Contains(string(rRead.Body), "b5 message 0") {
		t.Fatalf("the recall moved the read receipt: %s", rRead.Body)
	}

	c.do(t, http.MethodGet, recall, c.authSession(eve.IDStr)).
		RequireErrorEnvelope(t, http.StatusForbidden, "not_participant")
	c.do(t, http.MethodGet, recall, c.authMachine()).
		RequireErrorEnvelope(t, http.StatusForbidden, "session_required")
}
