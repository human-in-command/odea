package gemini

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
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

func TestReadTokensStatOnlyCacheHit(t *testing.T) {
	a := trialAgent(t)
	const (
		job  = "gemini-1795002529-1"
		conv = "d2529000-1111-2222-3333-444444444401"
	)
	path := a.transcriptPath(conv)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	lines := strings.Join([]string{
		`{"step_index":10,"type":"PLANNER_RESPONSE","input_tokens":1000,"cache_read_tokens":5000,"output_tokens":200}`,
		`{"step_index":11,"type":"PLANNER_RESPONSE","input_tokens":300,"cache_read_tokens":600,"output_tokens":30}`,
	}, "\n") + "\n"
	if err := os.WriteFile(path, []byte(lines), 0o600); err != nil {
		t.Fatal(err)
	}
	oldMod := time.Now().Add(-500 * time.Millisecond)
	if err := os.Chtimes(path, oldMod, oldMod); err != nil {
		t.Fatal(err)
	}

	last := 10
	req := int64(1)
	sid := int64(25291)
	c := &conversation{
		Key:               job,
		Job:               job,
		Conversation:      conv,
		SID:               sid,
		Code:              "rt2529a",
		Tokens:            &geminiTokens{Input: 1000, Output: 200, CacheRead: 5000, Turns: 1, Requests: &req},
		LastConfirmedStep: &last,
		inACPTurn:         true,
	}
	a.retain(c)
	loc, no := a.LocalSession(contract.SessionRef{SessionKey: job, SessionID: &sid})
	if no != nil {
		t.Fatal(no)
	}

	tok1, err := a.ReadTokens(loc)
	if err != nil || tok1 == nil {
		t.Fatalf("first ReadTokens: %+v %v", tok1, err)
	}
	if tok1.Input != 1300 || tok1.Output != 230 || tok1.CacheRead != 5600 || tok1.Requests != 2 {
		t.Fatalf("unexpected first totals: %+v", tok1)
	}

	cur := a.transcriptCursorFor(path)
	cur.mu.Lock()
	ver1 := cur.snap.stepsVer
	reset1 := cur.snap.resetVer
	cur.mu.Unlock()

	if os.Geteuid() != 0 {
		t.Cleanup(func() { _ = os.Chmod(path, 0o600) })
		if err := os.Chmod(path, 0o000); err != nil {
			t.Fatal(err)
		}
	}

	tok2, err := a.ReadTokens(loc)
	if err != nil || tok2 == nil {
		t.Fatalf("stat-only cache hit ReadTokens: %+v %v", tok2, err)
	}
	if *tok2 != *tok1 {
		t.Fatalf("cached ReadTokens = %+v, want %+v", tok2, tok1)
	}
	cur.mu.Lock()
	ver2 := cur.snap.stepsVer
	reset2 := cur.snap.resetVer
	cur.mu.Unlock()
	if ver2 != ver1 || reset2 != reset1 {
		t.Fatalf("stat-only hit mutated cursor versions: ver %d->%d reset %d->%d", ver1, ver2, reset1, reset2)
	}

	// Mutating the returned struct must not corrupt the cached copy.
	tok2.Input = 999999
	tok3, err := a.ReadTokens(loc)
	if err != nil || tok3 == nil || tok3.Input != 1300 {
		t.Fatalf("cache was mutated through returned pointer: %+v err=%v", tok3, err)
	}
}

func TestReadTokensIncrementalAppendDelta(t *testing.T) {
	a := trialAgent(t)
	const (
		job  = "gemini-1795002529-2"
		conv = "d2529000-1111-2222-3333-444444444402"
	)
	path := a.transcriptPath(conv)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	initial := `{"step_index":10,"type":"PLANNER_RESPONSE","input_tokens":1000,"cache_read_tokens":5000,"output_tokens":200}` + "\n"
	if err := os.WriteFile(path, []byte(initial), 0o600); err != nil {
		t.Fatal(err)
	}

	last := 10
	req := int64(1)
	sid := int64(25292)
	c := &conversation{
		Key:               job,
		Job:               job,
		Conversation:      conv,
		SID:               sid,
		Code:              "rt2529b",
		Tokens:            &geminiTokens{Input: 1000, Output: 200, CacheRead: 5000, Turns: 1, Requests: &req},
		LastConfirmedStep: &last,
		inACPTurn:         true,
	}
	a.retain(c)
	loc, no := a.LocalSession(contract.SessionRef{SessionKey: job, SessionID: &sid})
	if no != nil {
		t.Fatal(no)
	}

	tok1, err := a.ReadTokens(loc)
	if err != nil || tok1 == nil || tok1.Input != 1000 || tok1.Requests != 1 {
		t.Fatalf("initial ReadTokens: %+v err=%v", tok1, err)
	}
	cur := a.transcriptCursorFor(path)
	cur.mu.Lock()
	reset1 := cur.snap.resetVer
	cur.mu.Unlock()

	appendLine := func(s string) {
		t.Helper()
		f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o600)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.WriteString(s); err != nil {
			t.Fatal(err)
		}
		_ = f.Close()
	}

	// Incremental append of step 11 must update tokens without resetting cursor or sharing steps.
	appendLine(`{"step_index":11,"type":"PLANNER_RESPONSE","input_tokens":400,"cache_read_tokens":800,"output_tokens":40}` + "\n")
	tok2, err := a.ReadTokens(loc)
	if err != nil || tok2 == nil || tok2.Input != 1400 || tok2.Output != 240 || tok2.CacheRead != 5800 || tok2.Requests != 2 {
		t.Fatalf("after step 11 append: %+v err=%v", tok2, err)
	}
	cur.mu.Lock()
	shared2 := cur.snap.stepsShared
	cur.mu.Unlock()
	if shared2 {
		t.Fatal("incremental delta read must not mark steps map shared")
	}

	// Non-PLANNER_RESPONSE append keeps stepsVer unchanged and hits token cache.
	appendLine(`{"step_index":12,"type":"TOOL_RESPONSE","output":"ok"}` + "\n")
	tok3, err := a.ReadTokens(loc)
	if err != nil || tok3 == nil || *tok3 != *tok2 {
		t.Fatalf("after TOOL_RESPONSE append: %+v err=%v", tok3, err)
	}

	// Trailing complete JSON without newline counts transiently, then commits cleanly on newline.
	appendLine(`{"step_index":13,"type":"PLANNER_RESPONSE","input_tokens":200,"cache_read_tokens":300,"output_tokens":15}`)
	tok4, err := a.ReadTokens(loc)
	if err != nil || tok4 == nil || tok4.Input != 1600 || tok4.Output != 255 || tok4.Requests != 3 {
		t.Fatalf("trailing JSON without newline: %+v err=%v", tok4, err)
	}
	appendLine("\n")
	tok5, err := a.ReadTokens(loc)
	if err != nil || tok5 == nil || *tok5 != *tok4 {
		t.Fatalf("after newline completion: %+v err=%v", tok5, err)
	}

	// Subsequent committed append resumes delta mode with stepsShared=false.
	appendLine(`{"step_index":14,"type":"PLANNER_RESPONSE","input_tokens":100,"cache_read_tokens":200,"output_tokens":10}` + "\n")
	tok6, err := a.ReadTokens(loc)
	if err != nil || tok6 == nil || tok6.Input != 1700 || tok6.Output != 265 || tok6.Requests != 4 {
		t.Fatalf("after step 14 append: %+v err=%v", tok6, err)
	}

	cur.mu.Lock()
	reset2 := cur.snap.resetVer
	shared := cur.snap.stepsShared
	cur.mu.Unlock()
	if reset2 != reset1 {
		t.Fatalf("incremental appends unexpectedly reset cursor: %d -> %d", reset1, reset2)
	}
	if shared {
		t.Fatal("incremental delta reads must not mark steps map shared")
	}
}

func TestReadTokensFallbackOnTruncationAndRotation(t *testing.T) {
	a := trialAgent(t)
	const (
		job  = "gemini-1795002529-3"
		conv = "d2529000-1111-2222-3333-444444444403"
	)
	path := a.transcriptPath(conv)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	step11 := `{"step_index":11,"type":"PLANNER_RESPONSE","input_tokens":100,"cache_read_tokens":500,"output_tokens":10}` + "\n"
	step12 := `{"step_index":12,"type":"PLANNER_RESPONSE","input_tokens":200,"cache_read_tokens":700,"output_tokens":20}` + "\n"
	if err := os.WriteFile(path, []byte(step11+step12), 0o600); err != nil {
		t.Fatal(err)
	}

	last := 10
	req := int64(1)
	sid := int64(25293)
	c := &conversation{
		Key:               job,
		Job:               job,
		Conversation:      conv,
		SID:               sid,
		Code:              "rt2529c",
		Tokens:            &geminiTokens{Input: 1000, Output: 200, CacheRead: 5000, Turns: 1, Requests: &req},
		LastConfirmedStep: &last,
		inACPTurn:         true,
	}
	a.retain(c)
	loc, no := a.LocalSession(contract.SessionRef{SessionKey: job, SessionID: &sid})
	if no != nil {
		t.Fatal(no)
	}

	tok1, err := a.ReadTokens(loc)
	if err != nil || tok1 == nil || tok1.Input != 1300 || tok1.Output != 230 || tok1.CacheRead != 6200 || tok1.Requests != 3 {
		t.Fatalf("initial ReadTokens: %+v err=%v", tok1, err)
	}
	cur := a.transcriptCursorFor(path)
	cur.mu.Lock()
	reset1 := cur.snap.resetVer
	cur.mu.Unlock()

	// Truncation to empty file falls back cleanly and preserves reportedFloor monotonicity.
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	tok2, err := a.ReadTokens(loc)
	if err != nil || tok2 == nil || *tok2 != *tok1 {
		t.Fatalf("after truncation: %+v want %+v err=%v", tok2, tok1, err)
	}
	cur.mu.Lock()
	reset2 := cur.snap.resetVer
	cur.mu.Unlock()
	if reset2 <= reset1 {
		t.Fatalf("truncation must trigger cursor reset fallback: %d -> %d", reset1, reset2)
	}

	// Atomic rotation (new inode) with a new step 13 falls back to full read and adds step 13.
	tmp := path + ".rotated"
	step13 := `{"step_index":13,"type":"PLANNER_RESPONSE","input_tokens":500,"cache_read_tokens":1000,"output_tokens":50}` + "\n"
	if err := os.WriteFile(tmp, []byte(step13), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(tmp, path); err != nil {
		t.Fatal(err)
	}
	tok3, err := a.ReadTokens(loc)
	if err != nil || tok3 == nil || tok3.Input != 1800 || tok3.Output != 280 || tok3.CacheRead != 7200 || tok3.Requests != 4 {
		t.Fatalf("after rotation: %+v err=%v", tok3, err)
	}
	cur.mu.Lock()
	reset3 := cur.snap.resetVer
	cur.mu.Unlock()
	if reset3 <= reset2 {
		t.Fatalf("rotation must trigger cursor reset fallback: %d -> %d", reset2, reset3)
	}
}

func writeBenchmarkTranscript(b *testing.B, path string, totalSteps int) {
	b.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		b.Fatal(err)
	}
	var sb strings.Builder
	pad := strings.Repeat("p", 380)
	for i := 1; i <= totalSteps; i++ {
		if i%2 == 1 {
			sb.WriteString(`{"step_index":`)
			sb.WriteString(strconv.Itoa(i))
			sb.WriteString(`,"type":"TOOL_RESPONSE","created_at":"2026-12-20T10:00:00Z","output":"` + pad + `"}` + "\n")
		} else {
			sb.WriteString(`{"step_index":`)
			sb.WriteString(strconv.Itoa(i))
			sb.WriteString(`,"type":"PLANNER_RESPONSE","created_at":"2026-12-20T10:00:05Z","tool_calls":[],"input_tokens":1000,"cache_read_tokens":4000,"output_tokens":50}` + "\n")
		}
	}
	if err := os.WriteFile(path, []byte(sb.String()), 0o600); err != nil {
		b.Fatal(err)
	}
}

func BenchmarkReadTokens(b *testing.B) {
	const totalSteps = 500
	setupAgent := func(b *testing.B, age time.Duration) (*Agent, *conversation, *contract.LocalSession, string) {
		b.Helper()
		home := b.TempDir()
		a := &Agent{
			home:        home,
			fileState:   filepath.Join(home, "state", "gemini_agy.json"),
			convsFolder: filepath.Join(home, ".gemini", "antigravity-cli", "conversations"),
			convs:       map[string]*conversation{},
			byJob:       map[string]*conversation{},
			Journal:     func(string) {},
		}
		const (
			job  = "gemini-1795009999-1"
			conv = "b0000000-1111-2222-3333-444444444444"
		)
		path := a.transcriptPath(conv)
		writeBenchmarkTranscript(b, path, totalSteps)
		if age > 0 {
			ts := time.Now().Add(-age)
			if err := os.Chtimes(path, ts, ts); err != nil {
				b.Fatal(err)
			}
		}
		last := totalSteps - 2
		req := int64(totalSteps / 2)
		sid := int64(9999)
		c := &conversation{
			Key:               job,
			Job:               job,
			Conversation:      conv,
			SID:               sid,
			Code:              "bench1",
			Tokens:            &geminiTokens{Input: 10000, Output: 500, CacheRead: 40000, Turns: 10, Requests: &req},
			LastConfirmedStep: &last,
			inACPTurn:         true,
		}
		a.convs[c.Key] = c
		a.byJob[c.Job] = c
		loc, no := a.LocalSession(contract.SessionRef{SessionKey: job, SessionID: &sid})
		if no != nil {
			b.Fatal(no)
		}
		if _, err := a.ReadTokens(loc); err != nil {
			b.Fatal(err)
		}
		return a, c, loc, path
	}

	b.Run("StatCacheHit", func(b *testing.B) {
		a, _, loc, _ := setupAgent(b, time.Second)
		b.ReportAllocs()
		b.ResetTimer()
		for b.Loop() {
			if _, err := a.ReadTokens(loc); err != nil {
				b.Fatal(err)
			}
		}
	})

	b.Run("FastPollWithin100ms", func(b *testing.B) {
		a, _, loc, _ := setupAgent(b, 0)
		b.ReportAllocs()
		b.ResetTimer()
		for b.Loop() {
			if _, err := a.ReadTokens(loc); err != nil {
				b.Fatal(err)
			}
		}
	})

	b.Run("IncrementalAppend", func(b *testing.B) {
		a, _, loc, path := setupAgent(b, time.Second)
		f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o600)
		if err != nil {
			b.Fatal(err)
		}
		defer func() { _ = f.Close() }()
		b.ReportAllocs()
		b.ResetTimer()
		step := totalSteps + 1
		for b.Loop() {
			line := `{"step_index":` + strconv.Itoa(step) + `,"type":"PLANNER_RESPONSE","created_at":"2026-12-20T10:00:05Z","tool_calls":[],"input_tokens":100,"cache_read_tokens":400,"output_tokens":10}` + "\n"
			if _, err := f.WriteString(line); err != nil {
				b.Fatal(err)
			}
			if _, err := a.ReadTokens(loc); err != nil {
				b.Fatal(err)
			}
			step++
		}
	})

	b.Run("FullReReadUncached", func(b *testing.B) {
		_, _, _, path := setupAgent(b, time.Second)
		b.ReportAllocs()
		b.ResetTimer()
		for b.Loop() {
			raw, err := os.ReadFile(path)
			if err != nil {
				b.Fatal(err)
			}
			_, _ = transcriptStepTokens(string(raw))
		}
	})
}

func TestTranscriptStatusErrorCanceledAndCheckpoint(t *testing.T) {
	for _, status := range []string{"ERROR", "CANCELED", "CANCELLED"} {
		queue := strings.Join([]string{
			`{"step_index":1,"type":"USER_INPUT","created_at":"2026-12-20T10:00:00Z"}`,
			`{"step_index":2,"type":"PLANNER_RESPONSE","created_at":"2026-12-20T10:00:01Z","tool_calls":[{"name":"run_command"}]}`,
			`{"step_index":3,"type":"GENERIC","status":"` + status + `","created_at":"2026-12-20T10:00:05Z"}`,
		}, "\n")
		ts, _ := parseTranscriptString(queue)
		if !ts.known || ts.working || ts.lastStep != 3 || ts.since != "2026-12-20T10:00:05Z" {
			t.Fatalf("status %s did not end turn: %+v", status, ts)
		}
	}

	// CHECKPOINT at rest must not flip working=true or advance lastStep.
	atRest := strings.Join([]string{
		`{"step_index":1,"type":"USER_INPUT","created_at":"2026-12-20T10:00:00Z"}`,
		`{"step_index":2,"type":"PLANNER_RESPONSE","created_at":"2026-12-20T10:00:05Z","tool_calls":[]}`,
		`{"step_index":3,"type":"CHECKPOINT","created_at":"2026-12-20T10:00:06Z"}`,
	}, "\n")
	tsRest, _ := parseTranscriptString(atRest)
	if !tsRest.known || tsRest.working || tsRest.lastStep != 2 || tsRest.since != "2026-12-20T10:00:05Z" {
		t.Fatalf("CHECKPOINT at rest corrupted state: %+v", tsRest)
	}

	// CHECKPOINT mid-turn must keep working=true and lastStep on the real step.
	midTurn := strings.Join([]string{
		`{"step_index":1,"type":"USER_INPUT","created_at":"2026-12-20T10:00:00Z"}`,
		`{"step_index":2,"type":"CHECKPOINT","created_at":"2026-12-20T10:00:01Z"}`,
	}, "\n")
	tsMid, _ := parseTranscriptString(midTurn)
	if !tsMid.known || !tsMid.working || tsMid.lastStep != 1 {
		t.Fatalf("CHECKPOINT mid-turn corrupted state: %+v", tsMid)
	}
}
