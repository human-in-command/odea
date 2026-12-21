package operations

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestReadNamesMessageFiles(t *testing.T) {
	raw := []byte(`{"id":12,"kind":"message","thread_id":230,"content":"","created_at":"2026-01-01T00:00:00Z","author":{"handle":"bob@box"},"files":[{"id":7,"name":"plan.txt","archived":false},{"id":8,"name":"old.txt","archived":true}]}`)
	var msg messageItem
	if err := json.Unmarshal(raw, &msg); err != nil {
		t.Fatal(err)
	}
	got := Message(msg)
	lines := strings.Split(got, "\n")
	if len(lines) != 2 || lines[1] != `File "plan.txt" (#7) — to read it: odea file 230 7` {
		t.Errorf("%q", got)
	}
}
