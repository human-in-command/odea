package gemini

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"odea/connector/internal/contract"
)

func TestIncrementalTranscriptCursorHandlesAppendRewriteReplaceAndPartial(t *testing.T) {
	a := trialAgent(t)
	const convID = "e1111111-2222-3333-4444-555555555555"
	path := a.transcriptPath(convID)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}

	line1 := `{"step_index":1,"type":"USER_INPUT","created_at":"2026-12-20T10:00:00Z","padding":"` + strings.Repeat("a", 80) + `"}` + "\n"
	line2 := `{"step_index":2,"type":"PLANNER_RESPONSE","created_at":"2026-12-20T10:00:05Z","tool_calls":[{"name":"run_command"}],"input_tokens":100,"cache_read_tokens":200,"output_tokens":10}` + "\n"
	if err := os.WriteFile(path, []byte(line1+line2), 0o600); err != nil {
		t.Fatal(err)
	}

	ts1, steps1 := a.readTranscript(path)
	if !ts1.known || !ts1.working || ts1.lastStep != 2 || ts1.bgKind != bgKindCommand || steps1[2].Input != 100 {
		t.Fatalf("initial readTranscript: ts=%+v steps=%+v", ts1, steps1)
	}
	cur := a.transcriptCursorFor(path)
	cur.mu.Lock()
	off1 := cur.snap.offset
	cur.mu.Unlock()
	if off1 != int64(len(line1)+len(line2)) {
		t.Fatalf("offset = %d, want %d", off1, len(line1)+len(line2))
	}

	// Partial line without newline must not advance offset past complete lines.
	partial := `{"step_index":3,"type":"PLANNER_RESPONSE"`
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString(partial); err != nil {
		t.Fatal(err)
	}
	_ = f.Close()

	ts2, steps2 := a.readTranscript(path)
	if ts2.lastStep != 2 || len(steps2) != 1 {
		t.Fatalf("partial line affected state: ts=%+v steps=%+v", ts2, steps2)
	}
	cur.mu.Lock()
	off2 := cur.snap.offset
	cur.mu.Unlock()
	if off2 != off1 {
		t.Fatalf("partial line advanced offset to %d, want %d", off2, off1)
	}

	// Complete the line with newline -> incremental resume picks up step 3.
	rest := `,"created_at":"2026-12-20T10:00:10Z","tool_calls":[],"input_tokens":150,"cache_read_tokens":300,"output_tokens":20}` + "\n"
	f, err = os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString(rest); err != nil {
		t.Fatal(err)
	}
	_ = f.Close()

	ts3, steps3 := a.readTranscript(path)
	if ts3.working || ts3.lastStep != 3 || steps3[3].Input != 150 || steps3[2].Input != 100 {
		t.Fatalf("incremental append failed: ts=%+v steps=%+v", ts3, steps3)
	}
	// Earlier returned map must stay untouched after step 3 was appended.
	if _, has3 := steps1[3]; has3 {
		t.Fatal("earlier snapshot map mutated after subsequent read")
	}

	// In-place rewrite larger than previous offset resets cursor cleanly.
	rewritten := `{"step_index":1,"type":"PLANNER_RESPONSE","input_tokens":42,"cache_read_tokens":0,"output_tokens":7,"padding":"` + strings.Repeat("b", int(off2)+100) + `"}` + "\n"
	if err := os.WriteFile(path, []byte(rewritten), 0o600); err != nil {
		t.Fatal(err)
	}
	ts4, steps4 := a.readTranscript(path)
	if ts4.lastStep != 1 || len(steps4) != 1 || steps4[1].Input != 42 {
		t.Fatalf("in-place rewrite did not reset cursor: ts=%+v steps=%+v", ts4, steps4)
	}

	// Atomic rename replacement (new inode) resets cursor cleanly.
	tmp := path + ".tmp"
	replaced := `{"step_index":9,"type":"PLANNER_RESPONSE","input_tokens":77,"cache_read_tokens":0,"output_tokens":9}` + "\n"
	if err := os.WriteFile(tmp, []byte(replaced), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(tmp, path); err != nil {
		t.Fatal(err)
	}
	ts5, steps5 := a.readTranscript(path)
	if ts5.lastStep != 9 || len(steps5) != 1 || steps5[9].Input != 77 {
		t.Fatalf("inode replacement did not reset cursor: ts=%+v steps=%+v", ts5, steps5)
	}
}

func TestTranscriptConcurrentReadsRaceFree(t *testing.T) {
	a := trialAgent(t)
	const convID = "e2222222-2222-3333-4444-555555555555"
	path := a.transcriptPath(convID)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	c := &conversation{Key: "gemini-race-1", Job: "gemini-race-1", Conversation: convID, SID: 77, Code: "rc77", inACPTurn: true}
	a.retain(c)
	loc, no := a.LocalSession(contract.SessionRef{SessionKey: c.Key, SessionID: &c.SID})
	if no != nil {
		t.Fatal(no)
	}

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := range 20 {
			line := `{"step_index":` + string(rune('0'+i%10)) + `,"type":"PLANNER_RESPONSE","input_tokens":10,"output_tokens":2}` + "\n"
			f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
			if err == nil {
				_, _ = f.WriteString(line)
				_ = f.Close()
			}
		}
	}()
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 25 {
				_, _ = a.ReadTokens(loc)
				_, _, _ = a.ReadTurnState(loc)
				_, _, _ = a.ReadActivity(loc)
			}
		}()
	}
	wg.Wait()
}

func TestPersistCompactJSONAndPrunesOldEndedConversations(t *testing.T) {
	now := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	a := trialAgent(t)
	a.clock = func() time.Time { return now }

	oldEnded := &conversation{
		Key:          "k-old-ended",
		Job:          "k-old-ended",
		Conversation: "conv-old-ended",
		Folder:       "/repo",
		Terminated:   true,
		TerminatedAt: now.Add(-(endedConversationRetention + time.Hour)).UTC().Format(time.RFC3339Nano),
	}
	oldEndedWithScopes := &conversation{
		Key:          "k-old-ended-scopes",
		Job:          "k-old-ended-scopes",
		Conversation: "conv-old-ended-scopes",
		Folder:       "/repo",
		Terminated:   true,
		TerminatedAt: now.Add(-(endedConversationRetention + time.Hour)).UTC().Format(time.RFC3339Nano),
		Scopes:       []string{"odea-relay-old.scope"},
	}
	recentEnded := &conversation{
		Key:          "k-recent-ended",
		Job:          "k-recent-ended",
		Conversation: "conv-recent-ended",
		Folder:       "/repo",
		Terminated:   true,
		TerminatedAt: now.Add(-24 * time.Hour).UTC().Format(time.RFC3339Nano),
	}
	oldActive := &conversation{
		Key:          "k-old-active",
		Job:          "k-old-active",
		Conversation: "conv-old-active",
		Folder:       "/repo",
		TurnEnd:      now.Add(-30 * 24 * time.Hour).UTC().Format(time.RFC3339Nano),
	}
	legacyNoStamp := &conversation{
		Key:        "k-legacy-ended",
		Job:        "k-legacy-ended",
		Folder:     "/repo",
		Terminated: true,
	}

	rawSeed, err := json.Marshal([]*conversation{oldEnded, oldEndedWithScopes, recentEnded, oldActive, legacyNoStamp})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(a.fileState, rawSeed, 0o600); err != nil {
		t.Fatal(err)
	}

	// Seed a transcript cursor for oldEnded to verify cleanup on purge.
	_ = a.transcriptCursorFor(a.transcriptPath(oldEnded.Conversation))

	a.convs = map[string]*conversation{}
	a.byJob = map[string]*conversation{}
	a.load()

	a.mu.Lock()
	_, hasOldEnded := a.convs[oldEnded.Key]
	_, hasOldEndedJob := a.byJob[oldEnded.Job]
	_, hasOldEndedWithScopes := a.convs[oldEndedWithScopes.Key]
	_, hasOldEndedWithScopesJob := a.byJob[oldEndedWithScopes.Job]
	_, hasRecentEnded := a.convs[recentEnded.Key]
	_, hasOldActive := a.convs[oldActive.Key]
	legacy := a.convs[legacyNoStamp.Key]
	a.mu.Unlock()

	if hasOldEnded || hasOldEndedJob || hasOldEndedWithScopes || hasOldEndedWithScopesJob {
		t.Fatal("old terminated conversations (including with scopes) must be pruned")
	}
	if !hasRecentEnded || !hasOldActive {
		t.Fatalf("recent ended (%v) and old active (%v) must be preserved", hasRecentEnded, hasOldActive)
	}
	if legacy == nil || legacy.TerminatedAt == "" {
		t.Fatalf("legacy terminated conversation without timestamp must be stamped on load, got %+v", legacy)
	}

	a.tmu.Lock()
	_, hasCursor := a.transcripts[a.transcriptPath(oldEnded.Conversation)]
	a.tmu.Unlock()
	if hasCursor {
		t.Fatal("purged conversation transcript cursor must be dropped")
	}

	// Persisted JSON must be compact (no MarshalIndent indentation).
	disk, err := os.ReadFile(a.fileState)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(disk), "\n  ") {
		t.Fatalf("gemini_agy.json must use compact JSON without indentation, got:\n%s", disk)
	}
}

func TestTranscriptFastPathDoesNotRegressOnTrailingJSONWithoutNewline(t *testing.T) {
	a := trialAgent(t)
	const convID = "e3333333-2222-3333-4444-555555555555"
	path := a.transcriptPath(convID)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}

	line1 := `{"step_index":1,"type":"PLANNER_RESPONSE","created_at":"2026-12-20T10:00:00Z","tool_calls":[],"input_tokens":50,"cache_read_tokens":10,"output_tokens":5}` + "\n"
	tailLine := `{"step_index":2,"type":"PLANNER_RESPONSE","created_at":"2026-12-20T10:00:05Z","tool_calls":[{"name":"run_command"}],"input_tokens":120,"cache_read_tokens":40,"output_tokens":15}`
	if err := os.WriteFile(path, []byte(line1+tailLine), 0o600); err != nil {
		t.Fatal(err)
	}
	oldMod := time.Now().Add(-500 * time.Millisecond)
	if err := os.Chtimes(path, oldMod, oldMod); err != nil {
		t.Fatal(err)
	}

	ts1, steps1 := a.readTranscript(path)
	if !ts1.known || !ts1.working || ts1.lastStep != 2 || steps1[2].Input != 120 {
		t.Fatalf("first readTranscript = %+v steps=%+v, want step 2 working", ts1, steps1)
	}
	ts2, steps2 := a.readTranscript(path)
	if !ts2.known || !ts2.working || ts2.lastStep != 2 || steps2[2].Input != 120 {
		t.Fatalf("second readTranscript regressed = %+v steps=%+v, want step 2 working", ts2, steps2)
	}
}
