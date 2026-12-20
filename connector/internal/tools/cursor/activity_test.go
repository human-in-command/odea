package cursor

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"odea/connector/internal/contract"
	"odea/connector/internal/tools/turnspine"
)

// The context estimate, on two measured turns (turn 1 without a tool; turn 2
// with a file read = two calls, prefix read twice from cache).
func TestContextAfterTurn(t *testing.T) {
	t1 := cursorTokens{Input: 4, Output: 4, CacheRead: 8033, CacheWrite: 8715}
	t2 := cursorTokens{Input: 6, Output: 83, CacheRead: 33667, CacheWrite: 260}
	c1 := ContextAfterTurn(0, t1)
	if c1 != 16756 {
		t.Fatalf("premier tour : %d, attendu 16756", c1)
	}
	// The cache read of turn 2 (33,667, two calls) does NOT count: only what
	// entered the context is added.
	if c2 := ContextAfterTurn(c1, t2); c2 != 16756+6+260+83 {
		t.Fatalf("tour suivant : %d", c2)
	}
	if c := ContextAfterTurn(c1, cursorTokens{}); c != c1 {
		t.Fatalf("tour sans usage : %d", c)
	}
}

func TestResultUsage(t *testing.T) {
	cases := []struct {
		name   string
		output string
		want   cursorTokens
		ok     bool
	}{
		{"camelCase (CLI actuelle)",
			`{"type":"system"}` + "\n" + `{"type":"result","subtype":"success","usage":{"inputTokens":120,"outputTokens":30,"cacheReadTokens":4000,"cacheWriteTokens":500}}`,
			cursorTokens{Input: 120, Output: 30, CacheRead: 4000, CacheWrite: 500, Turns: 1, WithCacheWrite: true}, true},
		{"snake_case (version plus ancienne)",
			`{"type":"result","subtype":"success","usage":{"input_tokens":12,"output_tokens":3}}`,
			cursorTokens{Input: 12, Output: 3, Turns: 1}, true},
		{"résultat sans usage", `{"type":"result","subtype":"success","result":"ok"}`, cursorTokens{}, false},
		{"usage vide", `{"type":"result","usage":{}}`, cursorTokens{}, false},
		{"pas un résultat", `{"type":"assistant","usage":{"inputTokens":5}}`, cursorTokens{}, false},
		{"sortie vide", "", cursorTokens{}, false},
	}
	for _, c := range cases {
		got, ok := ResultUsage(c.output)
		if got != c.want || ok != c.ok {
			t.Errorf("%s : %+v %v, attendu %+v %v", c.name, got, ok, c.want, c.ok)
		}
	}
}

func testCursorAgent(t *testing.T) (*Agent, string) {
	t.Helper()
	d := t.TempDir()
	a := NewAgent(&fakeMachine{name: "linux"}, nil, nil)
	a.FileState = filepath.Join(d, "cursor_agent.json")
	a.attachments = filepath.Join(d, "jobs")
	a.cursorFolder = filepath.Join(d, "cursor")
	a.Convs = map[string]*conversation{}
	a.ByJob = map[string]*conversation{}
	return a, a.cursorFolder
}

func TestReadTokensTranscriptRequests(t *testing.T) {
	a, cursorDir := testCursorAgent(t)
	chatID := "a1b2c3d4-e5f6-7890-abcd-ef0123456789"
	c := &conversation{Record: turnspine.NewRecord("cursor-1-1", "cursor-1-1", "/repo", "demo", "worker", "")}
	a.Convs[c.SpineKey()] = c

	transcriptDir := filepath.Join(cursorDir, "projects", "demo-repo", "agent-transcripts", chatID)
	if err := os.MkdirAll(transcriptDir, 0o700); err != nil {
		t.Fatal(err)
	}
	transcriptPath := filepath.Join(transcriptDir, chatID+".jsonl")

	// Turn 1 with tool calls (3 assistant steps, including a >100 KiB line).
	bigPad := strings.Repeat("x", 110*1024)
	turn1Transcript := strings.Join([]string{
		`{"role":"user","message":{"content":[{"type":"text","text":"step 1"}]}}`,
		`{"role":"assistant","message":{"content":[{"type":"tool_use","name":"read"}]}}`,
		`{"role":"assistant","message":{"content":[{"type":"tool_use","name":"grep","note":"` + bigPad + `"}]}}`,
		`{"role":"assistant","message":{"content":[{"type":"text","text":"done"}]}}`,
	}, "\n") + "\n"
	if err := os.WriteFile(transcriptPath, []byte(turn1Transcript), 0o600); err != nil {
		t.Fatal(err)
	}

	out1 := `{"type":"result","subtype":"success","result":"ok","session_id":"` + chatID + `","usage":{"inputTokens":120,"outputTokens":45,"cacheReadTokens":4000,"cacheWriteTokens":500}}`
	a.collectFacts(c, out1, "")

	s := &contract.LocalSession{Tool: AgentTool, Key: c.SpineKey()}
	got, err := a.ReadTokens(s)
	if err != nil || got == nil {
		t.Fatalf("turn 1 ReadTokens: %+v err=%v", got, err)
	}
	want := contract.Tokens{Input: 120, Output: 45, CacheRead: 4000, CacheWrite: 500, Requests: 3, WithCacheWrite: true, WithRequests: true}
	if *got != want {
		t.Fatalf("turn 1 tokens = %+v, want %+v", *got, want)
	}

	// Turn 2 adds 2 more assistant steps (total 5).
	turn2Transcript := turn1Transcript + strings.Join([]string{
		`{"role":"user","message":{"content":[{"type":"text","text":"step 2"}]}}`,
		`{"role":"assistant","message":{"content":[{"type":"tool_use","name":"edit"}]}}`,
		`{"role":"assistant","message":{"content":[{"type":"text","text":"updated"}]}}`,
	}, "\n") + "\n"
	if err := os.WriteFile(transcriptPath, []byte(turn2Transcript), 0o600); err != nil {
		t.Fatal(err)
	}

	out2 := `{"type":"result","subtype":"success","result":"ok","session_id":"` + chatID + `","usage":{"inputTokens":80,"outputTokens":30,"cacheReadTokens":6000,"cacheWriteTokens":100}}`
	a.collectFacts(c, out2, "")

	got, err = a.ReadTokens(s)
	if err != nil || got == nil {
		t.Fatalf("turn 2 ReadTokens: %+v err=%v", got, err)
	}
	want = contract.Tokens{Input: 200, Output: 75, CacheRead: 10000, CacheWrite: 600, Requests: 5, WithCacheWrite: true, WithRequests: true}
	if *got != want {
		t.Fatalf("turn 2 tokens = %+v, want %+v", *got, want)
	}
}

func TestReadTokensMissingTranscript(t *testing.T) {
	a, _ := testCursorAgent(t)
	chatID := "b2c3d4e5-f6a7-8901-bcde-f01234567890"
	c := &conversation{Record: turnspine.NewRecord("cursor-2-1", "cursor-2-1", "/repo", "demo", "worker", "")}
	a.Convs[c.SpineKey()] = c

	out := `{"type":"result","subtype":"success","result":"ok","session_id":"` + chatID + `","usage":{"inputTokens":50,"outputTokens":20,"cacheReadTokens":1000,"cacheWriteTokens":0}}`
	a.collectFacts(c, out, "")

	s := &contract.LocalSession{Tool: AgentTool, Key: c.SpineKey()}
	got, err := a.ReadTokens(s)
	if err != nil || got == nil {
		t.Fatalf("ReadTokens: %+v err=%v", got, err)
	}
	if got.WithRequests || got.Requests != 0 {
		t.Fatalf("missing transcript must report WithRequests=false (unknown, never 0): got %+v", *got)
	}
	if got.Input != 50 || got.Output != 20 || got.CacheRead != 1000 {
		t.Fatalf("tokens = %+v, want input=50 output=20 cache_read=1000", *got)
	}
}

func TestReadTokensLegacyKeyAsConversation(t *testing.T) {
	a, cursorDir := testCursorAgent(t)
	chatID := "c3d4e5f6-a7b8-9012-cdef-012345678901"
	// Older session layout: Key holds the conversation ID (Key != Job) and Conversation is empty.
	c := &conversation{Record: turnspine.NewRecord(chatID, "cursor-3-1", "/repo", "demo", "worker", "")}
	a.Convs[c.SpineKey()] = c

	transcriptDir := filepath.Join(cursorDir, "projects", "demo-repo", "agent-transcripts", chatID)
	if err := os.MkdirAll(transcriptDir, 0o700); err != nil {
		t.Fatal(err)
	}
	transcript := strings.Join([]string{
		`{"role":"user","message":{"content":[{"type":"text","text":"hi"}]}}`,
		`{"role":"assistant","message":{"content":[{"type":"tool_use","name":"read"}]}}`,
		`{"role":"assistant","message":{"content":[{"type":"text","text":"ok"}]}}`,
	}, "\n") + "\n"
	if err := os.WriteFile(filepath.Join(transcriptDir, chatID+".jsonl"), []byte(transcript), 0o600); err != nil {
		t.Fatal(err)
	}

	out := `{"type":"result","subtype":"success","result":"ok","session_id":"` + chatID + `","usage":{"inputTokens":40,"outputTokens":15,"cacheReadTokens":500,"cacheWriteTokens":0}}`
	a.collectFacts(c, out, "")

	s := &contract.LocalSession{Tool: AgentTool, Key: c.SpineKey()}
	got, err := a.ReadTokens(s)
	if err != nil || got == nil {
		t.Fatalf("ReadTokens: %+v err=%v", got, err)
	}
	want := contract.Tokens{Input: 40, Output: 15, CacheRead: 500, Requests: 2, WithCacheWrite: true, WithRequests: true}
	if *got != want {
		t.Fatalf("legacy key tokens = %+v, want %+v", *got, want)
	}
}

func TestReadTokensWithCacheWrite(t *testing.T) {
	a, _ := testCursorAgent(t)

	// Explicit cacheWriteTokens=0 -> WithCacheWrite: true.
	c1 := &conversation{Record: turnspine.NewRecord("cursor-cw-1", "cursor-cw-1", "/repo", "demo", "worker", "")}
	a.Convs[c1.SpineKey()] = c1
	a.collectFacts(c1, `{"type":"result","subtype":"success","result":"ok","session_id":"d4e5f6a7-b8c9-0123-def0-123456789012","usage":{"inputTokens":40,"outputTokens":15,"cacheReadTokens":500,"cacheWriteTokens":0}}`, "")
	got1, err := a.ReadTokens(&contract.LocalSession{Tool: AgentTool, Key: c1.SpineKey()})
	if err != nil || got1 == nil || !got1.WithCacheWrite || got1.CacheWrite != 0 {
		t.Fatalf("expected WithCacheWrite=true with CacheWrite=0, got %+v err=%v", got1, err)
	}

	// Omitted cacheWriteTokens -> WithCacheWrite: false.
	c2 := &conversation{Record: turnspine.NewRecord("cursor-cw-2", "cursor-cw-2", "/repo", "demo", "worker", "")}
	a.Convs[c2.SpineKey()] = c2
	a.collectFacts(c2, `{"type":"result","subtype":"success","result":"ok","session_id":"e5f6a7b8-c9d0-1234-ef01-234567890123","usage":{"inputTokens":40,"outputTokens":15,"cacheReadTokens":500}}`, "")
	got2, err := a.ReadTokens(&contract.LocalSession{Tool: AgentTool, Key: c2.SpineKey()})
	if err != nil || got2 == nil || got2.WithCacheWrite || got2.CacheWrite != 0 {
		t.Fatalf("expected WithCacheWrite=false when omitted, got %+v err=%v", got2, err)
	}
}
