package delivery

// The witnesses produced once by the Python (`agora_livraison.py`), with a
// fake API (testdata/temoins_python.json): the dropped text, the welcome of
// a Claude Code session (response returned to the hook shim and calls to
// Odea), byte for byte. The file is immutable: no test writes it. The texts
// the binary owns now (English) are compared to it; a text that changes is
// updated in Go code, never in the witness.

import (
	"bytes"
	"encoding/json"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"odea/connector/internal/api"
	"odea/connector/internal/contract"
	"odea/shared/apiv3"
)

type formatWitness struct {
	Item      json.RawMessage `json:"item"`
	Sujet     bool            `json:"sujet"`
	Pied      bool            `json:"pied"`
	Acces     string          `json:"acces"`
	Normalise json.RawMessage `json:"normalise,omitempty"`
	Texte     *string         `json:"texte"`
}

type outageWitness struct {
	Kind   string  `json:"kind"`
	Detail string  `json:"detail"`
	Duree  float64 `json:"duree"`
	Texte  string  `json:"texte"`
}

type cursorWitness struct {
	A *string `json:"a"`
	B *string `json:"b"`
	R *string `json:"r"`
}

type callWitness struct {
	Methode string          `json:"methode"`
	Chemin  string          `json:"chemin"`
	Corps   json.RawMessage `json:"corps"`
	Session *int64          `json:"session"`
}

type welcomeWitness struct {
	Scenario string          `json:"scenario"`
	Geste    string          `json:"geste"`
	Signal   json.RawMessage `json:"signal"`
	Reponse  json.RawMessage `json:"reponse"`
	Appels   []callWitness   `json:"appels"`
}

type witnessesData struct {
	Formats  []formatWitness  `json:"formats"`
	Pannes   []outageWitness  `json:"pannes"`
	Curseurs []cursorWitness  `json:"curseurs"`
	Accueils []welcomeWitness `json:"accueils"`
}

func witnesses(t *testing.T) witnessesData {
	t.Helper()
	b, err := os.ReadFile("testdata/temoins_python.json")
	if err != nil {
		t.Fatal(err)
	}
	var out witnessesData
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestFormatWitnesses(t *testing.T) {
	tm := witnesses(t)
	n := 0
	for i := range tm.Formats {
		c := &tm.Formats[i]
		wireItem(servedPart(t, c.Item))
		m, err := Normalize(c.Item)
		if err != nil {
			t.Fatalf("normaliser %s : %v", string(c.Item), err)
		}
		if c.Texte == nil {
			t.Errorf("témoin sans texte : %s", string(c.Item))
			continue
		}
		got := Format(m, c.Sujet, c.Pied, c.Acces)
		if got != *c.Texte {
			t.Errorf("format %s (subject %v, footer %v, %s)\n go: %q\n py: %q", string(c.Item),
				c.Sujet, c.Pied, c.Acces, got, *c.Texte)
		}
		n++
	}
	if n < 100 {
		t.Errorf("only %d witnesses", n)
	}
}

// servedPart is a witness item without "for", which the frozen witnesses carry
// and the server does not send.
func servedPart(t *testing.T, item json.RawMessage) json.RawMessage {
	t.Helper()
	var out struct {
		Kind       string                     `json:"kind"`
		Cursor     string                     `json:"cursor"`
		Breadcrumb json.RawMessage            `json:"breadcrumb,omitempty"`
		Message    map[string]json.RawMessage `json:"message,omitempty"`
	}
	decoder := json.NewDecoder(bytes.NewReader(item))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&out); err != nil {
		t.Fatal(err)
	}
	delete(out.Message, "for")
	raw, err := json.Marshal(out)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestOutageAndCursorWitnesses(t *testing.T) {
	tm := witnesses(t)
	for i := range tm.Pannes {
		c := &tm.Pannes[i]
		got := AnnounceOutage(c.Kind, c.Detail, c.Duree)
		if got != c.Texte {
			t.Errorf("outage %v: %q", c.Duree, got)
		}
	}
	strOr := func(p *string) string {
		if p == nil {
			return ""
		}
		return *p
	}
	for _, c := range tm.Curseurs {
		if got := Further(strOr(c.A), strOr(c.B)); got != strOr(c.R) {
			t.Errorf("plus_loin(%v, %v) = %q, py %v", c.A, c.B, got, c.R)
		}
	}
}

// fakeMachine: the ancestry of the hook shim (999 → 4242 → …).
type fakeMachine struct {
	contract.Machine
	parents map[int]int
}

func (f fakeMachine) Name() string { return "linux" }
func (f fakeMachine) System() contract.System {
	fake := false
	return contract.System{OS: "linux", Kernel: "6.8.0", Arch: "x86_64", WSL: &fake, Version: "Ubuntu 24.04"}
}
func (f fakeMachine) Parent(pid int) (int, error) {
	if p, ok := f.parents[pid]; ok {
		return p, nil
	}
	return 0, errors.New("inconnu")
}
func (f fakeMachine) CommandLine(int) ([]string, error)        { return nil, errors.New("non") }
func (f fakeMachine) ProcessAlive(int, string) (bool, error)   { return true, nil }
func (f fakeMachine) ListenLocal(string) (net.Listener, error) { return nil, errors.New("non") }

type recordedCall struct {
	method, path string
	body         any
	session      int64
}

func fakeCall(scenario string, journal *[]recordedCall) func(string, string, any, time.Duration, int64) (any, error) {
	return func(m, ch string, body any, _ time.Duration, session int64) (any, error) {
		*journal = append(*journal, recordedCall{m, ch, body, session})
		switch {
		case m == "POST" && ch == "/api/v3/sessions":
			switch scenario {
			case "injoignable":
				return nil, &api.Unreachable{Reason: "URLError : connect: connection refused"}
			case "refus":
				return nil, api.NewRefusal(403, map[string]any{"error": "repo_inconnu", "why": "dépôt inconnu", "what_to_do": "le déclarer"})
			}
			identity := apiv3.DeclareSessionIdentity{Machine: "host", Repo: "demo-ops", AgentType: "claude-code",
				Handle: "demo-ops-claude", Name: "demo-ops-claude"}
			if scenario == "sans_code" {
				// The server's null role and missing code: off the contract, so kept literal.
				return map[string]any{"session_id": 61, "role": nil, "identity": map[string]any{
					"machine": identity.Machine, "repo": identity.Repo, "agent_type": identity.AgentType,
					"handle": identity.Handle, "name": identity.Name,
				}, "wake_mode": "push"}, nil
			}
			return apiv3.DeclareSessionResponse{SessionID: 61, Code: "dalor", Role: "pilote",
				WakeMode: apiv3.WakeModePush, Identity: identity}, nil
		case m == "GET":
			switch scenario {
			case "fiche_refusee":
				return nil, api.NewRefusal(404, map[string]any{"error": "inconnue", "why": "session close"})
			case "fiche_injoignable":
				return nil, &api.Unreachable{Reason: "TimeoutError : timed out"}
			}
			return apiv3.SessionWelcomeResponse{Text: "FICHE complète\nligne 2\n"}, nil
		}
		return nil, errors.New("appel inattendu " + ch)
	}
}

// addClaudeFields reproduces `tools/claude.(*Claude).AddFields`
// (contract.DeclarationFields): pid and system, moved out of this package —
// `delivery` cannot import `tools/claude` (which imports `delivery`, for
// Unsubscribed etc.), so this witness stays here, identical, so that
// TestWelcomeWitnesses keeps covering DeclarationBody.
func addClaudeFields(sig contract.Signal) contract.ToolFields {
	rawShell := sig.Shell
	shell := filepath.Base(strings.ReplaceAll(rawShell, `\`, "/"))
	if rawShell == "" {
		shell = ""
	}
	if strings.HasSuffix(strings.ToLower(shell), ".exe") {
		shell = shell[:len(shell)-4]
	}
	if shell != "" {
		if r := []rune(shell); len(r) > 40 {
			shell = string(r[:40])
		}
	}
	return contract.ToolFields{PID: sig.PID, Shell: shell}
}

func TestWelcomeWitnesses(t *testing.T) {
	tm := witnesses(t)
	for i := range tm.Accueils {
		c := &tm.Accueils[i]
		scenario := c.Scenario
		if scenario == "sans_depot" {
			// the Python declared such a session as "aucun"; a folder outside any
			// project is no longer declared (TestWelcomeOutsideProjectIsNotDeclared).
			continue
		}
		parents := map[int]int{999: 4242}
		if scenario == "hors_ascendance" {
			parents = map[int]int{999: 1}
		}
		var journal []recordedCall
		a := NewWelcome(v3TimedCall(t, fakeCall(scenario, &journal)), fakeMachine{parents: parents}, nil)
		a.Tools = []contract.Tool{&fakeTool{name: "claude-code", label: "Claude Code", fields: addClaudeFields}}
		a.Root = func(cwd string) string {
			if cwd == "/tmp/nulle-part" {
				return ""
			}
			return "/home/alice/demo-ops"
		}
		if scenario == "exclu" {
			a.ToolState = func(string) string { return "excluded" }
		}
		sig, err := decodeGenericJSON(c.Signal)
		if err != nil {
			t.Fatal(err)
		}
		r := a.Start(sig, 999, true)
		gotBytes, err := encodeJSON(r)
		if err != nil {
			t.Fatal(err)
		}
		gotVal, _ := decodeGenericJSON(gotBytes)
		wantVal, _ := decodeGenericJSON(c.Reponse)
		if !jsonNumberSafeEqual(gotVal, wantVal) {
			t.Errorf("%s %s:\n go: %s\n py: %s", scenario, c.Geste, string(gotBytes), string(c.Reponse))
		}
		if len(c.Appels) != len(journal) {
			t.Errorf("%s %s : %d appels, py %d", scenario, c.Geste, len(journal), len(c.Appels))
			continue
		}
		for idx, p := range c.Appels {
			g := journal[idx]
			var wantSess int64
			if p.Session != nil {
				wantSess = *p.Session
			}
			if g.method != p.Methode || g.path != p.Chemin || g.session != wantSess {
				t.Errorf("%s %s call %d meta: go=(%s %s %d) py=(%s %s %d)",
					scenario, c.Geste, idx, g.method, g.path, g.session, p.Methode, p.Chemin, wantSess)
				continue
			}
			gotBodyBytes, _ := encodeJSON(g.body)
			gotBody, _ := decodeGenericJSON(gotBodyBytes)
			wantBody, _ := decodeGenericJSON(p.Corps)
			if !jsonNumberSafeEqual(gotBody, wantBody) {
				t.Errorf("%s %s call %d body:\n go: %s\n py: %s", scenario, c.Geste, idx, string(gotBodyBytes), string(p.Corps))
			}
		}
	}
}

// A folder in no project (no git root, no approved folder) is never declared:
// the session is refused with a reason and the connector makes no call to Odea.
func TestWelcomeOutsideProjectIsNotDeclared(t *testing.T) {
	var journal []recordedCall
	a := NewWelcome(v3TimedCall(t, fakeCall("sans_depot", &journal)), fakeMachine{parents: map[int]int{999: 4242}}, nil)
	a.Tools = []contract.Tool{&fakeTool{name: "claude-code", label: "Claude Code", fields: addClaudeFields}}
	a.Root = func(string) string { return "" }
	sig := map[string]any{"outil": "claude-code", "cle": "8b0c-1", "pid": 4242, "cwd": "/tmp/nulle-part",
		"mode": "bypassPermissions", "source": "startup", "socket": "/tmp/s.sock", "jeton": "j", "shell": "/bin/bash"}
	var rep testStartReply
	decodeTestJSON(t, a.Start(sig, 999, true), &rep)
	if rep.Served || rep.Refusal != "outside_project" {
		t.Fatalf("got %+v", rep)
	}
	if len(journal) != 0 {
		t.Fatalf("no call expected, got %d", len(journal))
	}
}
