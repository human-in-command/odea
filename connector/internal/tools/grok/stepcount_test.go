package grok

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"odea/connector/internal/tools/turnspine"
)

const stepUsage = `{"type":"usage","usage":{"input_tokens":10,"output_tokens":4,"cache_read_input_tokens":85,"cache_creation_input_tokens":0}}` + "\n"

// noteTurn: the result of a whole turn, as the fold of a finished turn gives it.
func noteTurn(a *Agent, c *conversation, output string) {
	a.noteResult(c, ParseOutput(output), output)
}

func countTestTurn(t *testing.T) (*Agent, *conversation, *persistedTurn, string) {
	t.Helper()
	a := newTestAgent()
	a.FileState = filepath.Join(t.TempDir(), "grok.json")
	c := &conversation{Record: turnspine.Record{Key: "grok-count-1", Job: "grok-count-1", Folder: t.TempDir()}}
	a.Convs[c.SpineKey()] = c
	out := filepath.Join(t.TempDir(), "t.out")
	if err := os.WriteFile(out, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	return a, c, &persistedTurn{PID: 1, Output: out, StartedAt: "2026-12-22T10:00:00Z"}, out
}

func appendTo(t *testing.T, path, s string) {
	t.Helper()
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	if _, err := f.WriteString(s); err != nil {
		t.Fatal(err)
	}
}

func readOutput(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// A step is counted as soon as it is written, not when the turn ends.
func TestStepsAreCountedWhileTheTurnRuns(t *testing.T) {
	a, c, ev, out := countTestTurn(t)
	appendTo(t, out, stepUsage)
	a.countProgress(c, ev)
	if c.Tokens == nil || c.Tokens.Requests != 1 || c.Tokens.Input != 10 || c.Tokens.Turns != 1 {
		t.Fatalf("one step mid-turn: %+v", c.Tokens)
	}
	a.countProgress(c, ev) // nothing new: nothing added
	appendTo(t, out, stepUsage)
	a.countProgress(c, ev)
	if c.Tokens.Requests != 2 || c.Tokens.Turns != 1 {
		t.Fatalf("two steps of one turn: %+v", c.Tokens)
	}
}

// The end of the turn adds only what lies beyond what was counted, and counts
// the turn once.
func TestTurnEndDoesNotCountAgain(t *testing.T) {
	a, c, ev, out := countTestTurn(t)
	appendTo(t, out, stepUsage+stepUsage)
	a.countProgress(c, ev)
	appendTo(t, out, stepUsage) // written after the last look
	a.settleCount(c, ev, readOutput(t, out))
	if c.Tokens.Requests != 3 || c.Tokens.Input != 30 || c.Tokens.Turns != 1 {
		t.Fatalf("three steps, one turn: %+v", c.Tokens)
	}
	a.countProgress(c, ev) // a late look of the watcher adds nothing
	if c.Tokens.Requests != 3 {
		t.Fatalf("late look: %+v", c.Tokens)
	}
}

// A connector restarted mid-turn keeps the count: the persisted conversation
// resumes where it stopped, and nothing already counted is counted again.
func TestCountSurvivesARestart(t *testing.T) {
	a, c, ev, out := countTestTurn(t)
	appendTo(t, out, stepUsage)
	a.countProgress(c, ev)
	raw, err := json.Marshal(c)
	if err != nil {
		t.Fatal(err)
	}
	var back conversation
	if err := json.Unmarshal(raw, &back); err != nil {
		t.Fatal(err)
	}
	appendTo(t, out, stepUsage)
	a.countProgress(&back, ev)
	a.settleCount(&back, ev, readOutput(t, out))
	if back.Tokens.Requests != 2 || back.Tokens.Turns != 1 {
		t.Fatalf("after the restart: %+v", back.Tokens)
	}
}

// An interrupted turn keeps the steps it finished; a half-written line is not a step.
func TestInterruptedTurnKeepsItsSteps(t *testing.T) {
	a, c, ev, out := countTestTurn(t)
	appendTo(t, out, stepUsage+stepUsage[:40])
	a.countProgress(c, ev)
	if c.Tokens.Requests != 1 {
		t.Fatalf("a cut line is not a step: %+v", c.Tokens)
	}
	a.settleCount(c, ev, readOutput(t, out))
	if c.Tokens.Requests != 1 || c.Tokens.Turns != 1 {
		t.Fatalf("%+v", c.Tokens)
	}
}

// The end event repeats no usage when the steps were already counted: its
// tokens must not add a step.
func TestEndEventDoesNotAddAStepAfterCountedSteps(t *testing.T) {
	a, c, ev, out := countTestTurn(t)
	appendTo(t, out, stepUsage)
	a.countProgress(c, ev)
	appendTo(t, out, `{"type":"end","stopReason":"end_turn","input_tokens":999,"output_tokens":9}`+"\n")
	a.settleCount(c, ev, readOutput(t, out))
	if c.Tokens.Requests != 1 || c.Tokens.Input != 10 {
		t.Fatalf("end event counted as a step: %+v", c.Tokens)
	}
}

// A turn without any usage event counts its end event as its single step, once,
// even when the end arrives after a live look.
func TestEndOnlyTurnIsCountedOnce(t *testing.T) {
	a, c, ev, out := countTestTurn(t)
	appendTo(t, out, `{"type":"text","text":"hello"}`+"\n")
	a.countProgress(c, ev)
	if c.Tokens != nil {
		t.Fatalf("no step yet: %+v", c.Tokens)
	}
	appendTo(t, out, `{"type":"end","stopReason":"end_turn","input_tokens":1200,"output_tokens":30,"cache_read_input_tokens":300}`+"\n")
	a.countProgress(c, ev)
	a.settleCount(c, ev, readOutput(t, out))
	if c.Tokens.Requests != 1 || c.Tokens.Input != 1200 || c.Tokens.Turns != 1 {
		t.Fatalf("end-only turn: %+v", c.Tokens)
	}
}

// Counted while it runs, in pieces of any size, a recorded turn gives the same
// total as its whole output parsed at once, the way it was counted before.
func TestCountedTotalEqualsWholeTurn(t *testing.T) {
	recorded, err := os.ReadFile(filepath.Join("testdata", "turn-two-steps.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	full := string(recorded)
	a, c, ev, out := countTestTurn(t)
	for i := 0; i < len(full); i += 7 { // cut lines in the middle, on purpose
		end := min(i+7, len(full))
		appendTo(t, out, full[i:end])
		a.countProgress(c, ev)
	}
	a.settleCount(c, ev, readOutput(t, out))

	whole := addSteps(nil, ParseOutput(full), "")
	got := c.Tokens
	if got.Requests != whole.Requests || got.Input != whole.Input || got.Output != whole.Output ||
		got.CacheRead != whole.CacheRead || got.CacheWrite != whole.CacheWrite ||
		got.WithCacheWrite != whole.WithCacheWrite || got.Context != whole.Context {
		t.Fatalf("counted %+v, whole turn %+v", got, whole)
	}
	if got.Requests != 2 || got.Turns != 1 {
		t.Fatalf("two steps, one turn: %+v", got)
	}
}

// A turn found dead at startup, never watched: its whole output is counted once.
func TestUnwatchedTurnIsCountedAtItsEnd(t *testing.T) {
	a, c, ev, out := countTestTurn(t)
	appendTo(t, out, stepUsage+stepUsage)
	a.settleCount(c, ev, readOutput(t, out))
	if c.Tokens.Requests != 2 || c.Tokens.Turns != 1 {
		t.Fatalf("%+v", c.Tokens)
	}
}

// Settling the same turn twice adds nothing the second time.
func TestSettlingTwiceCountsOnce(t *testing.T) {
	a, c, ev, out := countTestTurn(t)
	appendTo(t, out, stepUsage+stepUsage)
	a.settleCount(c, ev, readOutput(t, out))
	a.settleCount(c, ev, readOutput(t, out))
	if c.Tokens.Requests != 2 || c.Tokens.Turns != 1 {
		t.Fatalf("counted twice: %+v", c.Tokens)
	}
}

// An open count of ANOTHER turn never lends its offset: the next turn is counted whole.
func TestOpenCountOfAnotherTurnIsLeftAside(t *testing.T) {
	a, c, ev, out := countTestTurn(t)
	appendTo(t, out, stepUsage+stepUsage+stepUsage)
	a.countProgress(c, ev) // three steps counted, the count still open
	next := &persistedTurn{PID: 2, Output: filepath.Join(t.TempDir(), "next.out"), StartedAt: "2026-12-22T11:00:00Z"}
	if err := os.WriteFile(next.Output, []byte(stepUsage), 0o600); err != nil {
		t.Fatal(err)
	}
	a.settleCount(c, next, stepUsage)
	if c.Tokens.Requests != 4 || c.Tokens.Turns != 2 {
		t.Fatalf("%+v", c.Tokens)
	}
}

// A turn no output file names (no key) is counted whole at its end, each time it
// is folded, as before the live count: it has no count to keep.
func TestUnnamedTurnIsCountedWhole(t *testing.T) {
	a, c, _, _ := countTestTurn(t)
	a.settleCount(c, nil, stepUsage+stepUsage)
	if c.Tokens == nil || c.Tokens.Requests != 2 || c.Tokens.Turns != 1 {
		t.Fatalf("%+v", c.Tokens)
	}
}

// The fold's output is only its last mebibyte: a turn longer than that is counted
// from its file, whole.
func TestSettleCountsFromTheFileNotTheFoldedOutput(t *testing.T) {
	a, c, ev, out := countTestTurn(t)
	const lines = 10000 // more than a mebibyte
	full := strings.Repeat(stepUsage, lines)
	appendTo(t, out, full)
	folded := full[len(full)-(1<<20):]
	a.settleCount(c, ev, folded)
	if c.Tokens.Requests != lines || c.Tokens.Input != 10*lines || c.Tokens.Turns != 1 {
		t.Fatalf("a turn beyond a mebibyte: %+v", c.Tokens)
	}
}

// A look while the turn runs, then the end: a turn longer than a mebibyte is
// counted once, not again from the folded part.
func TestSettleAfterALookAboveAMebibyteCountsOnce(t *testing.T) {
	a, c, ev, out := countTestTurn(t)
	const lines = 10000
	full := strings.Repeat(stepUsage, lines)
	appendTo(t, out, full)
	a.countProgress(c, ev)
	folded := full[len(full)-(1<<20):]
	a.settleCount(c, ev, folded)
	if c.Tokens.Requests != lines || c.Tokens.Turns != 1 {
		t.Fatalf("counted again: %+v", c.Tokens)
	}
}
