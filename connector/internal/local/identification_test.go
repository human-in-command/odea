package local

import (
	"encoding/json"
	"errors"
	"net"
	"os"
	"strings"
	"testing"

	"odea/connector/internal/contract"
)

// The case table of test_commande_agora.py (Identification), ported as is:
// an error here makes a session speak in another's name.

func decodeTestSessions(t *testing.T, raw string) []SessionEntry {
	t.Helper()
	var out []SessionEntry
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func testSessions(t *testing.T) []SessionEntry {
	t.Helper()
	return decodeTestSessions(t, `[
	 {"session_id": 61, "code": "ralab", "agent_type": "claude-code", "session_key": "cle-61", "pid": 1000},
	 {"session_id": 70, "code": "bivok", "agent_type": "claude-code", "session_key": "cle-70", "pid": 1000},
	 {"session_id": 52, "code": "dalor", "agent_type": "claude-code", "session_key": "cle-52", "pid": 2000},
	 {"session_id": 9, "code": "zorai", "agent_type": "zcode", "session_key": "sess_abc", "pid": null}]`)
}

// hintTool: a minimal contract.Tool, only contract.IdentificationHints
// (Pick no longer hardcodes CLAUDE_CODE_SESSION_ID/ZCODE_SESSION_ID, it
// reads them from the tool registry).
type hintTool struct {
	name  string
	vars  []string
	multi bool
}

func (o hintTool) Name() string                                        { return o.name }
func (o hintTool) ShortName() string                                   { return o.name }
func (o hintTool) Label() string                                       { return o.name }
func (o hintTool) DetectInstallation() (*contract.Installation, error) { return nil, nil }
func (o hintTool) LocalSession(contract.SessionRef) (*contract.LocalSession, *contract.No) {
	return nil, nil
}
func (o hintTool) Version(*contract.LocalSession) string { return "" }
func (o hintTool) IdentificationVariables() []string     { return o.vars }
func (o hintTool) MultipleSessionsPerProcess() bool      { return o.multi }

// testTools: the registry in the order of `outils.All` (Claude Code, then
// ZCode).
var testTools = []contract.Tool{
	hintTool{"claude-code", []string{"CLAUDE_CODE_SESSION_ID"}, false},
	hintTool{"zcode", []string{"ZCODE_SESSION_ID"}, true},
}

func TestPickAncestry(t *testing.T) {
	s := testSessions(t)
	i, err := Pick([]int{4242, 4241, 1000}, map[int][2]string{1000: {"claude-code", "cle-70"}}, s, testTools, nil, "")
	if err != nil || i.SessionID != 70 || i.Source != "ascendance" || i.Detail != "process claude-code 1000" || len(i.Notes) != 0 {
		t.Fatalf("%+v %v", i, err)
	}
	i, _ = Pick([]int{4242, 1000}, map[int][2]string{1000: {"claude-code", "cle-inconnue"}}, s, testTools, nil, "")
	if i.SessionID != 70 {
		t.Errorf("la plus récente des sessions du pid : %d", i.SessionID)
	}
	i, _ = Pick([]int{4242, 1000}, map[int][2]string{1000: {"claude-code", "cle-61"}}, s, testTools,
		map[string]string{"ODEA_SESSION_ID": "52"}, "dalor")
	if i.SessionID != 61 || len(i.Notes) != 2 ||
		i.Notes[0] != "-s dalor ignored: this shell belongs to session \"ralab\"" ||
		i.Notes[1] != "variable ODEA_SESSION_ID=52 stale, ignored" {
		t.Errorf("%+v", i)
	}
	// proof by the negative: an undeclared session does not borrow the
	// inherited variable
	_, err = Pick([]int{4242, 3000, 1000}, map[int][2]string{3000: {"claude-code", "cle-off"}, 1000: {"claude-code", "cle-61"}},
		s, testTools, map[string]string{"ODEA_SESSION_ID": "61", "CLAUDE_CODE_SESSION_ID": "cle-61"}, "")
	var rl *LocalRefusal
	if !errors.As(err, &rl) || rl.Code != "undeclared_session" || !strings.Contains(rl.Line(), "3000") {
		t.Errorf("%v", err)
	}
	other := decodeTestSessions(t, `[{"session_id": 80, "code": "mirou", "agent_type": "cursor", "session_key": "c", "pid": 5555}]`)
	i, _ = Pick([]int{4242, 5555}, nil, append(s, other...), testTools, nil, "")
	if i.SessionID != 80 || i.Source != "ascendance" || i.Detail != "process 5555 declared by the session" {
		t.Errorf("%+v", i)
	}
}

func TestPickVariables(t *testing.T) {
	s := testSessions(t)
	cases := []struct {
		indices  map[string]string
		explicit string
		expected int64
		detail   string
	}{
		{map[string]string{"ODEA_SESSION_ID": "52"}, "", 52, "ODEA_SESSION_ID"},
		{map[string]string{"ODEA_SESSION_CODE": "dalor"}, "", 52, "ODEA_SESSION_CODE"},
		{map[string]string{"CLAUDE_CODE_SESSION_ID": "cle-61", "ODEA_SESSION_ID": "52"}, "", 61, "CLAUDE_CODE_SESSION_ID"},
		{map[string]string{"ZCODE_SESSION_ID": "sess_abc"}, "", 9, "ZCODE_SESSION_ID"},
		{map[string]string{"ODEA_SESSION_ID": "52"}, "bivok", 70, "-s"},
		{nil, "61", 61, "-s"},
	}
	for _, c := range cases {
		i, err := Pick([]int{4242, 4241}, nil, s, testTools, c.indices, c.explicit)
		if err != nil || i.SessionID != c.expected || i.Detail != c.detail {
			t.Errorf("%v %q : %+v %v", c.indices, c.explicit, i, err)
		}
	}
	for _, c := range []struct {
		indices  map[string]string
		explicit string
	}{{nil, ""}, {map[string]string{"ODEA_SESSION_ID": "999"}, ""},
		{map[string]string{"CLAUDE_CODE_SESSION_ID": "cle-d-ailleurs"}, ""}, {nil, "zzzzz"}} {
		_, err := Pick([]int{4242}, nil, s, testTools, c.indices, c.explicit)
		var rl *LocalRefusal
		if !errors.As(err, &rl) || rl.Code != "unknown_session" || !strings.Contains(rl.Line(), "→") {
			t.Errorf("%v %q : %v", c.indices, c.explicit, err)
		}
	}
}

// The Codex daemon carries every session and sets CODEX_THREAD_ID in the
// environment of the commands of each, while the ODEA_SESSION_* it was
// started with reach all of them: the thread is tried first, so a shell speaks
// for its own session. -s <code> still designates a session explicitly, and a
// thread nobody declared is refused.
func TestPickCodexThreadPrevailsOverInheritedSession(t *testing.T) {
	const one, two = "0199c1d2-7c30-7a41-9f0e-2f4a6b8c0d11", "0199c1d2-8d41-7b52-8a1f-3a5b6c7d0e22"
	extra := decodeTestSessions(t, `[
		{"session_id": 31, "code": "nalvo", "agent_type": "codex", "session_key": "`+one+`", "pid": null},
		{"session_id": 32, "code": "pruve", "agent_type": "codex", "session_key": "`+two+`", "pid": null}
	]`)
	s := append(testSessions(t), extra...)
	// the registry order of outils.All: Claude Code, ZCode, then Codex
	registry := append(append([]contract.Tool{}, testTools...), hintTool{"codex", []string{"CODEX_THREAD_ID"}, true})

	i, err := Pick([]int{4242, 4241}, nil, s, registry, map[string]string{"CODEX_THREAD_ID": one, "ODEA_SESSION_ID": "32"}, "")
	if err != nil || i.SessionID != 31 || i.Source != "variable" || i.Detail != "CODEX_THREAD_ID" {
		t.Fatalf("the thread must prevail over the inherited session: %+v %v", i, err)
	}
	i, err = Pick([]int{4242, 4241}, nil, s, registry, map[string]string{"CODEX_THREAD_ID": one}, "pruve")
	if err != nil || i.SessionID != 32 || i.Source != "code" {
		t.Fatalf("-s must prevail over the thread: %+v %v", i, err)
	}
	_, err = Pick([]int{4242, 4241}, nil, s, registry, map[string]string{"CODEX_THREAD_ID": "0199c1d2-0000-7000-8000-00000000ffff"}, "")
	var rl *LocalRefusal
	if !errors.As(err, &rl) || rl.Code != "unknown_session" {
		t.Fatalf("an undeclared thread: unknown_session expected, got %v", err)
	}
}

type parentsMachine struct {
	contract.Machine
	parents map[int]int
}

func (m parentsMachine) Parent(pid int) (int, error) {
	p, ok := m.parents[pid]
	if !ok {
		return 0, os.ErrNotExist
	}
	return p, nil
}

func (parentsMachine) Peer(net.Conn) (int, int, error) { return 0, 0, nil }

func TestAncestryAndPIDGuard(t *testing.T) {
	m := parentsMachine{parents: map[int]int{4242: 4241, 4241: 1000, 1000: 1}}
	if a := Ancestry(m, 4242, MaxAncestry); len(a) != 3 || a[2] != 1000 {
		t.Errorf("%v", a)
	}
	if a := Ancestry(m, 0, MaxAncestry); len(a) != 0 {
		t.Errorf("%v", a)
	}
	if a := Ancestry(m, 9999, MaxAncestry); len(a) != 1 {
		t.Errorf("sans parent connu : le seul pid, %v", a)
	}
	if err := VerifyAncestry("claude-code", 1000, true, 4242, m); err != nil {
		t.Errorf("la session est un ancêtre : %v", err)
	}
	for name, e := range map[string]error{
		"sans pid":        VerifyAncestry("claude-code", 0, false, 4242, m),
		"pair inconnu":    VerifyAncestry("claude-code", 1000, true, 0, m),
		"hors ascendance": VerifyAncestry("claude-code", 2000, true, 4242, m),
	} {
		var rl *DeliveryRefusal
		if !errors.As(e, &rl) || rl.Code != "outside_session" {
			t.Errorf("%s : %v", name, e)
		}
	}
	var rl *DeliveryRefusal
	if err := VerifyAncestry("zcode", 0, false, 4242, m); !errors.As(err, &rl) || rl.Code != "outside_session" {
		t.Errorf("zcode sans pid : refus attendu, %v", err)
	}
	if err := VerifyAncestry("zcode", 4241, true, 4242, m); err != nil {
		t.Errorf("zcode, processus dans l'ascendance : %v", err)
	}
}

// In a multi-session engine (zcode app-server), ZCODE_SESSION_ID set in the
// child shell prevails over the key guessed by the shared process: a sister
// session in an autonomous wake-up keeps its identity (and -s <code> is not
// rejected), an undeclared internal sub-agent is refused, and a sub-shell
// without the variable keeps the previous fallback.
func TestPickProcessMultiSession(t *testing.T) {
	sibling := decodeTestSessions(t, `[{"session_id": 10, "code": "hagol", "agent_type": "zcode", "session_key": "sess_def", "pid": null}]`)
	s := append(testSessions(t), sibling...)
	proc := map[int][2]string{935083: {"zcode", "sess_def"}}

	// Sister "zorai" (sess_abc) woken by a background task while "hagol"
	// (sess_def) is in flight.
	i, err := Pick([]int{99999, 935083}, proc, s, testTools, map[string]string{"ZCODE_SESSION_ID": "sess_abc"}, "zorai")
	if err != nil || i.SessionID != 9 || i.Code != "zorai" || len(i.Notes) != 0 {
		t.Fatalf("sœur en réveil autonome : attendu session 9 « zorai » sans note, obtenu %+v (%v)", i, err)
	}

	// Internal ZCode sub-agent (sess_subagent_42, ignored at declaration):
	// must not borrow "hagol".
	_, err = Pick([]int{99999, 935083}, proc, s, testTools, map[string]string{"ZCODE_SESSION_ID": "sess_subagent_42"}, "")
	var rl *LocalRefusal
	if !errors.As(err, &rl) || rl.Code != "undeclared_session" {
		t.Fatalf("internal sub-agent not declared: undeclared_session expected, got %v", err)
	}

	// Sub-shell with a purged environment (empty ZCODE_SESSION_ID): the
	// previous fallback holds.
	i, err = Pick([]int{99999, 935083}, proc, s, testTools, nil, "")
	if err != nil || i.SessionID != 10 || i.Code != "hagol" {
		t.Fatalf("sous-shell sans env : attendu repli sur 10 « hagol », obtenu %+v (%v)", i, err)
	}
}

func TestSessionEntryDecodeTolerance(t *testing.T) {
	var valid SessionEntry
	if err := json.Unmarshal([]byte(`{"session_id":42,"code":true,"handle":123,"agent_type":"claude-code","session_key":"","pid":99}`), &valid); err != nil {
		t.Fatalf("unmarshal valid: %v", err)
	}
	if valid.SessionID != 42 || valid.Code != "True" || valid.Handle != "123" || !valid.HasKey || valid.SessionKey != "" || !valid.HasPID || valid.PID != 99 {
		t.Fatalf("unexpected decoded entry: %+v", valid)
	}

	var nonIntPID SessionEntry
	if err := json.Unmarshal([]byte(`{"session_id":7,"code":false,"handle":null,"session_key":123,"pid":99.5}`), &nonIntPID); err != nil {
		t.Fatalf("unmarshal non-int pid: %v", err)
	}
	if nonIntPID.SessionID != 7 || nonIntPID.Code != "False" || nonIntPID.Handle != "" || nonIntPID.HasKey || nonIntPID.HasPID {
		t.Fatalf("unexpected non-int pid entry: %+v", nonIntPID)
	}

	for _, bad := range []string{`{}`, `{"session_id":null}`, `{"session_id":"abc"}`, `{"session_id":42.5}`, `{"session_id":true}`} {
		var entry SessionEntry
		if err := json.Unmarshal([]byte(bad), &entry); err == nil {
			t.Fatalf("expected error for %s, got %+v", bad, entry)
		}
	}
}

func TestPickProcessMultiSessionLink(t *testing.T) {
	sibling := decodeTestSessions(t, `[{"session_id": 10, "code": "hagol", "agent_type": "zcode", "session_key": "sess_def", "pid": null}]`)
	all := append(testSessions(t), sibling...)
	proc := map[int][2]string{935083: {"zcode", "sess_def"}}
	single := map[int][2]string{1000: {"claude-code", "cle-70"}}
	cases := []struct {
		name string
		pids []int
		proc map[int][2]string
		env  map[string]string
		want int64
		link CallerLink
	}{
		{"multi-session tool with its variable", []int{99999, 935083}, proc,
			map[string]string{"ZCODE_SESSION_ID": "sess_abc"}, 9, LinkToolProcessVariable},
		{"multi-session tool without its variable", []int{99999, 935083}, proc, nil, 10, LinkDesignation},
		{"single-session tool keeps the process link", []int{4242, 1000}, single, nil, 70, LinkProcess},
	}
	for _, tc := range cases {
		found, err := Pick(tc.pids, tc.proc, all, testTools, tc.env, "")
		if err != nil || found.SessionID != tc.want {
			t.Fatalf("%s : session %d expected, got %+v (%v)", tc.name, tc.want, found, err)
		}
		if found.Link != tc.link {
			t.Errorf("%s : link %q expected, got %q", tc.name, tc.link, found.Link)
		}
	}
}

func TestPickSharedCode(t *testing.T) {
	shared := decodeTestSessions(t, `[
		{"session_id": 41, "code": "nalvo", "agent_type": "claude-code", "session_key": "key-41", "pid": 1000},
		{"session_id": 42, "code": "nalvo", "agent_type": "claude-code", "session_key": "key-42", "pid": 2000}
	]`)
	cases := []struct {
		name     string
		asc      []int
		env      map[string]string
		explicit string
		want     int64
		link     CallerLink
	}{
		{"its processes", []int{4242, 1000}, map[string]string{"ODEA_SESSION_ID": "42"}, "nalvo", 41, LinkProcess},
		{"ODEA_SESSION_ID", nil, map[string]string{"ODEA_SESSION_ID": "41"}, "nalvo", 41, LinkDesignation},
		{"ODEA_SESSION_ID before the tool key", nil,
			map[string]string{"ODEA_SESSION_ID": "41", "CLAUDE_CODE_SESSION_ID": "key-42"}, "nalvo", 41, LinkDesignation},
		{"tool key", nil, map[string]string{"CLAUDE_CODE_SESSION_ID": "key-41"}, "nalvo", 41, LinkToolVariable},
		{"tool key, foreign ODEA_SESSION_ID", nil,
			map[string]string{"ODEA_SESSION_ID": "999", "CLAUDE_CODE_SESSION_ID": "key-41"}, "nalvo", 41, LinkToolVariable},
		{"session code and ODEA_SESSION_ID", nil,
			map[string]string{"ODEA_SESSION_CODE": "nalvo", "ODEA_SESSION_ID": "41"}, "", 41, LinkDesignation},
		{"number", nil, nil, "41", 41, LinkDesignation},
		{"-s, nothing", nil, nil, "nalvo", 0, ""},
		{"-s, foreign proofs", nil,
			map[string]string{"ODEA_SESSION_ID": "999", "CLAUDE_CODE_SESSION_ID": "key-999"}, "nalvo", 0, ""},
		{"session code, nothing", nil, map[string]string{"ODEA_SESSION_CODE": "nalvo"}, "", 0, ""},
	}
	for _, tc := range cases {
		found, err := Pick(tc.asc, nil, shared, testTools, tc.env, tc.explicit)
		if tc.want == 0 {
			var refusal *LocalRefusal
			if !errors.As(err, &refusal) || refusal.Code != "session_ambiguous" || !strings.HasSuffix(refusal.WhatToDo, ": 41, 42") {
				t.Errorf("%s: session_ambiguous with both numbers expected, got %+v (%v)", tc.name, found, err)
			}
			continue
		}
		if err != nil || found.SessionID != tc.want || found.Link != tc.link {
			t.Errorf("%s: session %d by %q expected, got %+v (%v)", tc.name, tc.want, tc.link, found, err)
		}
	}
}
