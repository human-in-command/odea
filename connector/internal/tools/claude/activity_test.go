package claude

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"odea/connector/internal/contract"
	"odea/connector/internal/machine"
)

func entry(t *testing.T, j string) *RegistryEntry {
	t.Helper()
	var e RegistryEntry
	if err := json.Unmarshal([]byte(j), &e); err != nil {
		t.Fatal(err)
	}
	return &e
}

// shell is a turn, waiting is not one.
func TestRegistryInTurnShellAndWaiting(t *testing.T) {
	cases := []struct {
		status      string
		turn, known bool
	}{
		{"busy", true, true},
		{"shell", false, true},
		{"idle", false, true},
		{"waiting", false, true},
		{"autre", false, false},
	}
	for _, c := range cases {
		turn, known := RegistryInTurn(entry(t, `{"status":"`+c.status+`"}`))
		if turn != c.turn || known != c.known {
			t.Errorf("%s : (%v, %v), attendu (%v, %v)", c.status, turn, known, c.turn, c.known)
		}
	}
}

func TestRegistryActivity(t *testing.T) {
	cases := []struct {
		j     string
		a     contract.Activity
		known bool
	}{
		{`{"status":"busy","statusUpdatedAt":1791000000000}`,
			contract.Activity{State: contract.ActivityWorking, Detail: "tour", Since: "2026-10-03T04:00:00.000000Z"}, true},
		{`{"status":"shell"}`, contract.Activity{State: contract.ActivityIdle, Detail: "job de fond", Background: true}, true},
		{`{"status":"waiting","waitingFor":"dialog open"}`, contract.Activity{State: contract.ActivityWaiting, Detail: "dialog open"}, true},
		{`{"status":"idle"}`, contract.Activity{State: contract.ActivityIdle}, true},
		{`{"status":"inconnu"}`, contract.Activity{}, false},
		{`{}`, contract.Activity{}, false},
	}
	for _, c := range cases {
		a, known := RegistryActivity(entry(t, c.j))
		if a != c.a || known != c.known {
			t.Errorf("%s : %+v %v, attendu %+v %v", c.j, a, known, c.a, c.known)
		}
	}
}

// A waitingFor that is not a plain label (a command, a path) does not leave the
// machine.
func TestRegistryActivityWaitingNotRepeated(t *testing.T) {
	for _, w := range []string{"rm -rf /tmp/x", "Bash(git push)", "/home/x", "", "a"} {
		a, _ := RegistryActivity(entry(t, `{"status":"waiting","waitingFor":"`+w+`"}`))
		if a.State != contract.ActivityWaiting || a.Detail != "" {
			t.Errorf("%q : %+v", w, a)
		}
	}
}

const transcriptTokens = `{"type":"user","message":{"role":"user","content":"x usage"}}
{"type":"assistant","message":{"id":"m1","model":"claude-x","usage":{"input_tokens":10,"output_tokens":5,"cache_read_input_tokens":100,"cache_creation_input_tokens":20}}}
{"type":"assistant","message":{"id":"m1","model":"claude-x","usage":{"input_tokens":10,"output_tokens":5,"cache_read_input_tokens":100,"cache_creation_input_tokens":20}}}
{"type":"assistant","isSidechain":true,"message":{"id":"s1","model":"claude-x","usage":{"input_tokens":1000,"output_tokens":1000}}}
{"type":"assistant","message":{"id":"m0","model":"<synthetic>","usage":{"input_tokens":7,"output_tokens":7}}}
{"type":"assistant","message":{"id":"m2","model":"claude-x","usage":{"input_tokens":3,"output_tokens":4,"cache_read_input_tokens":200,"cache_creation_input_tokens":0}}}
`

func TestAddTokensOneCountPerMessage(t *testing.T) {
	var tk contract.Tokens
	var prompt int64
	var split bool
	seenSet := map[string]struct{}{}
	read := AddTokens([]byte(transcriptTokens), seenSet, &tk, &prompt, &split)
	if read != len(transcriptTokens) {
		t.Fatalf("lu %d sur %d", read, len(transcriptTokens))
	}
	want := contract.Tokens{Input: 13, Output: 9, CacheRead: 300, CacheWrite: 20, Requests: 2}
	if tk != want {
		t.Fatalf("%+v, attendu %+v", tk, want)
	}
}

// A cut line is not read: it is read whole on the next pass, and a message
// already counted is not counted twice.
func TestAddTokensCutLine(t *testing.T) {
	var tk contract.Tokens
	var prompt int64
	var split bool
	seenSet := map[string]struct{}{}
	cut := len(transcriptTokens) - 20
	read := AddTokens([]byte(transcriptTokens[:cut]), seenSet, &tk, &prompt, &split)
	if tk.Requests != 1 {
		t.Fatalf("avant la coupure : %+v", tk)
	}
	AddTokens([]byte(transcriptTokens[read:]), seenSet, &tk, &prompt, &split)
	if tk.Requests != 2 || tk.Input != 13 {
		t.Fatalf("après : %+v", tk)
	}
	AddTokens([]byte(transcriptTokens), seenSet, &tk, &prompt, &split)
	if tk.Requests != 2 {
		t.Fatalf("relu : %+v", tk)
	}
}

func TestReadTokensWithCacheWriteZero(t *testing.T) {
	dir := t.TempDir()
	projDir := filepath.Join(dir, "projects", "p1")
	if err := os.MkdirAll(projDir, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(projDir, "k1.jsonl")
	line := `{"type":"assistant","message":{"id":"m1","model":"claude-x","usage":{"input_tokens":10,"output_tokens":5,"cache_read_input_tokens":100,"cache_creation_input_tokens":0}}}` + "\n"
	if err := os.WriteFile(path, []byte(line), 0o600); err != nil {
		t.Fatal(err)
	}
	c := New(machine.LocalePath(), nil, nil)
	c.root = dir
	s := &contract.LocalSession{Tool: Tool, Key: "k1"}
	got, err := c.ReadTokens(s)
	if err != nil || got == nil {
		t.Fatalf("ReadTokens: %+v err=%v", got, err)
	}
	if !got.WithCacheWrite || got.CacheWrite != 0 {
		t.Fatalf("expected WithCacheWrite=true with CacheWrite=0, got %+v", *got)
	}
}
