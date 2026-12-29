package operations

import (
	"bytes"
	"encoding/json"
	"net"
	"odea/connector/internal/v3fake"
	"os"
	"sort"
	"testing"
	"time"

	"odea/connector/internal/api"
	"odea/connector/internal/contract"
	"odea/connector/internal/grammar"
	"odea/connector/internal/pyjson"
)

func s(v any) string { return pyjson.Str(v) }

// The witnesses: the Python's `ServeurLocal.traiter`, produced once, with a
// scripted fake API (testdata/temoins_python.json). Each case is replayed:
// same calls to Odea (method, path, body, session), same response, byte for
// byte. The file is immutable: no test writes it.

type fakeMachine struct{ parents map[int]int }

func (fakeMachine) Name() string                             { return "faux" }
func (fakeMachine) System() contract.System                  { return contract.System{OS: "linux"} }
func (fakeMachine) ProcessAlive(int, string) (bool, error)   { return true, nil }
func (fakeMachine) ProcessStart(int) (string, error)         { return "1", nil }
func (fakeMachine) CommandLine(int) ([]string, error)        { return nil, nil }
func (fakeMachine) Lock(string) (contract.Lock, error)       { return nil, nil }
func (fakeMachine) ListenLocal(string) (net.Listener, error) { return nil, nil }
func (fakeMachine) Peer(net.Conn) (int, int, error)          { return 0, 0, nil }
func (fakeMachine) Service() contract.Service                { return nil }
func (fakeMachine) PointerPath() contract.Pointer            { return nil }
func (fakeMachine) LogHint() string                          { return "" }

// Capabilities: not exercised by these witnesses, neutral values are enough
// to satisfy contrat.Machine.
func (fakeMachine) ACLProtection() bool            { return false }
func (fakeMachine) GraphicalDisplay() bool         { return true }
func (fakeMachine) ReliableHomeVariable() bool     { return true }
func (fakeMachine) SystemErrorName(uintptr) string { return "" }
func (fakeMachine) DetachedLaunchProven() bool     { return false }

func (m fakeMachine) Parent(pid int) (int, error) {
	p, ok := m.parents[pid]
	if !ok {
		return 0, os.ErrNotExist
	}
	return p, nil
}

type fakeTool struct{}

func (fakeTool) Name() string                                        { return "claude-code" }
func (fakeTool) ShortName() string                                   { return "claude" }
func (fakeTool) Label() string                                       { return "Claude Code" }
func (fakeTool) DetectInstallation() (*contract.Installation, error) { return nil, nil }
func (fakeTool) LocalSession(contract.SessionRef) (*contract.LocalSession, *contract.No) {
	return nil, nil
}
func (fakeTool) Version(*contract.LocalSession) string { return "" }
func (fakeTool) ProcessSessions() map[int]string {
	return map[int]string{1000: "cle-61", 3000: "cle-off"}
}

// commandArgs holds the arguments of one command. It stays free JSON by
// nature: the keys come from the command's grammar and each handler reads its
// own, so no single struct covers them all.
type commandArgs map[string]any

// wireRequest is the request Handle reads: the protocol version,
// the command, its arguments and the caller's hints.
type wireRequest struct {
	V       int64             `json:"v"`
	Command string            `json:"command"`
	Args    commandArgs       `json:"args"`
	Hints   map[string]string `json:"hints,omitempty"`
	French  []any             `json:"french,omitempty"`
}

// toWireBody decodes a value that must be a JSON object into a wireBody.
func toWireBody(t *testing.T, v any) wireBody {
	t.Helper()
	var out wireBody
	d := json.NewDecoder(bytes.NewReader([]byte(pyjson.Dumps(v, -1))))
	d.UseNumber()
	if err := d.Decode(&out); err != nil {
		t.Fatal(err)
	}
	return out
}

func callHandle(t *testing.T, sv *Service, req any, pid int, aPID bool) *pyjson.Object {
	t.Helper()
	var raw []byte
	if req != nil {
		var err error
		raw, err = json.Marshal(req)
		if err != nil {
			t.Fatal(err)
		}
	}
	repBytes := sv.Handle(raw, pid, aPID)
	v, err := pyjson.Load(repBytes)
	if err != nil {
		t.Fatal(err)
	}
	return pyjson.Obj(v)
}

func toMap(t *testing.T, v any) any {
	var out any
	d := json.NewDecoder(bytes.NewReader([]byte(pyjson.Dumps(v, -1))))
	d.UseNumber()
	if err := d.Decode(&out); err != nil {
		t.Fatal(err)
	}
	return out
}

// The frozen witnesses whose replies the server's types cannot hold: they keep
// the route check, not the reply check. Each entry is a deviation that the reply
// check reveals in the Python witness (testdata/temoins_python.json), named
// with the field or value that the shared type of its route does not hold. The
// witness file is immutable, so a deviation stays declared until the server's
// types change.
var offContractWitnesses = map[string]bool{
	"fils":                true, // GET threads: "muted" is not in the thread list
	"fil":                 true, // GET thread: "steps" is not in the thread detail
	"lire":                true, // GET messages: "for_me" is not in the messages page
	"lire_depuis":         true, // GET messages: "for_me" is not in the messages page
	"lire_nouveaux":       true, // GET messages: "note" is not in the messages page
	"lire_json":           true, // GET messages: "for_me" is not in the messages page
	"ecrire":              true, // POST messages: a reminder is a string, the type holds a ConductReminder
	"demandes":            true, // GET me/requests: an item's "author" has a shape MessageAuthor does not hold
	"demande":             true, // GET requests: an answer option is a string, the type holds an int
	"ouvrir":              true, // POST threads: "reminders" is not in the thread
	"ouvrir_message":      true, // POST threads: "reminders" is not in the thread
	"inviter":             true, // POST participants: "pending_invitation" is not in the invite reply
	"demander_entree_n":   true, // POST join-requests: "warned" is a number, the type holds a list
	"quitter":             true, // POST leave: "mandate_lifted" is not in the leave reply
	"quitter_createur":    true, // POST leave: "mandate_lifted" is not in the leave reply
	"quitter_ligne_agent": true, // POST leave: "mandate_lifted" is not in the leave reply
	"contexte":            true, // GET capabilities: "percent" is 61.7, the type holds an int
	"capacites":           true, // GET capabilities: a capability entry is a string, the type holds an object
	"ariane":              true, // GET breadcrumbs: "next_cursor" is a string, the type holds an int64
	"postes":              true, // GET machines: a number where the overview type holds an object
	"postes_vide":         true, // GET machines: "items" is not in the machines overview
	"terminer":            true, // POST terminate: "id" is not in the terminate reply
}

func TestPythonWitnesses(t *testing.T) {
	b, err := os.ReadFile("testdata/temoins_python.json")
	if err != nil {
		t.Fatal(err)
	}
	v, err := pyjson.Load(b)
	if err != nil {
		t.Fatal(err)
	}
	root := pyjson.Obj(v)
	fixed, _ := time.Parse(time.RFC3339, root.Get("fixe").(string))
	Now = func() time.Time { return fixed }
	defer func() { Now = time.Now }()
	g, err := grammar.Embedded()
	if err != nil {
		t.Fatal(err)
	}
	sessions := root.Get("sessions")
	cases := pyjson.List(root.Get("cas"))
	if len(cases) < 90 {
		t.Fatalf("only %d cases", len(cases))
	}
	for _, x := range cases {
		c := pyjson.Obj(x)
		name := c.Get("nom").(string)
		t.Run(name, func(t *testing.T) {
			script := pyjson.List(c.Get("script"))
			calls := []any{}
			wrongOne := v3fake.SessionCall(t, func(method, path string, body any, session int64) (any, error) {
				if path == "/api/v3/connector/sessions" {
					return pyjson.O("sessions", sessions), nil
				}
				var s any
				if session != 0 {
					s = session
				}
				calls = append(calls, []any{method, path, body, s})
				if len(script) == 0 {
					return pyjson.New(), nil
				}
				r := pyjson.Obj(script[0])
				script = script[1:]
				switch {
				case r.Has("refus"):
					l := pyjson.List(r.Get("refus"))
					code, _ := pyjson.Int(l[0])
					var body wireBody
					if o := pyjson.Obj(l[1]); o != nil {
						body = toWireBody(t, o)
					}
					e := api.NewRefusal(int(code), body)
					if o := pyjson.Obj(l[1]); o != nil {
						e.PyBody = o
					}
					return nil, e
				case r.Has("injoignable"):
					return nil, &api.Unreachable{Reason: r.Get("injoignable").(string)}
				}
				if offContractWitnesses[name] {
					return v3fake.OffContract(r.Get("ok")), nil
				}
				return r.Get("ok"), nil
			})
			sv := &Service{API: wrongOne, APIRaw: func(_, method, path string, body any, session int64) (json.RawMessage, error) {
				return rawOf(func(method, path string, body any) (any, error) {
					return wrongOne(method, path, body, session)
				})(method, path, body)
			}, Machine: fakeMachine{map[int]int{4242: 1000, 1000: 1, 3333: 3000, 3000: 1}},
				Tools: []contract.Tool{fakeTool{}}, Grammar: g}
			if e, ok := c.Get("etat_outil").(string); ok {
				sv.ToolState = func(string) string { return e }
			}
			pid, _ := pyjson.Int(c.Get("pid"))
			rep := callHandle(t, sv, toMap(t, c.Get("requete")), int(pid), true)
			if got, want := pyjson.Dumps(rep, -1), pyjson.Dumps(c.Get("reponse"), -1); got != want {
				t.Errorf("response\n go: %s\n py: %s", got, want)
			}
			if got, want := pyjson.Dumps(calls, -1), pyjson.Dumps(c.Get("appels"), -1); got != want {
				t.Errorf("calls\n go: %s\n py: %s", got, want)
			}
		})
	}
}

// Each command of the grammar has its operation, and vice versa (`aide` is
// served without a session).
func TestGrammarOperationsAgreement(t *testing.T) {
	g, err := grammar.Embedded()
	if err != nil {
		t.Fatal(err)
	}
	views := map[string]bool{}
	for _, c := range g.Commands {
		views[c.Name] = true
		if c.Name == "help" {
			continue
		}
		if Table[grammar.ResolveName(c.Name)] == nil {
			t.Errorf("%s : pas de geste", c.Name)
		}
	}
	for _, n := range names() {
		if !views[n] {
			t.Errorf("operation %s: absent from the grammar", n)
		}
	}
}

// names: the commands that have an operation, sorted (the agreement test).
func names() []string {
	var out []string
	for k := range Table {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// The ping says the version of the binary in "version" (semver),
// "connecteur" remains the version of the local socket ("1"); without
// BinaryVersion, the response of the Python witness.
func TestPingBinaryVersion(t *testing.T) {
	g, err := grammar.Embedded()
	if err != nil {
		t.Fatal(err)
	}
	sv := &Service{Machine: fakeMachine{}, Grammar: g, BinaryVersion: "0.1.40"}
	rep := callHandle(t, sv, wireRequest{V: int64(g.Protocol), Command: "ping"}, 4242, true)
	if pyjson.Str(rep.Get("version")) != "0.1.40" || pyjson.Str(rep.Get("connector")) != "1" || pyjson.Str(rep.Get("output")) != "pong" {
		t.Fatalf("%s", pyjson.Dumps(rep, -1))
	}
	sv.BinaryVersion = ""
	if rep := callHandle(t, sv, wireRequest{V: int64(g.Protocol), Command: "ping"}, 4242, true); rep.Has("version") {
		t.Fatalf("sans version : %s", pyjson.Dumps(rep, -1))
	}
}

func TestServiceSessionsTypedAndSkipsInvalid(t *testing.T) {
	calls := 0
	sv := &Service{
		API: func(method, path string, body any, session int64) (any, error) {
			calls++
			if method != "GET" || path != "/api/v3/connector/sessions" || session != 0 {
				t.Fatalf("unexpected API call: %s %s %d", method, path, session)
			}
			return pyjson.O("sessions", []any{
				pyjson.O("session_id", int64(15), "code", "ab12", "handle", "h@m", "agent_type", "claude-code", "session_key", "k15", "pid", int64(500)),
				pyjson.O("code", "missing-id"),
				pyjson.O("session_id", 15.5, "code", "float-id"),
				nil,
			}), nil
		},
	}
	sv.APIRaw = rawAPI(sv.API)

	got, err := sv.Sessions(FreshSessionsS)
	if err != nil {
		t.Fatalf("Sessions: %v", err)
	}
	if len(got) != 1 || got[0].SessionID != 15 || got[0].Code != "ab12" || !got[0].HasKey || got[0].SessionKey != "k15" || !got[0].HasPID || got[0].PID != 500 {
		t.Fatalf("unexpected sessions: %+v", got)
	}

	cached, err := sv.Sessions(FreshSessionsS)
	if err != nil || len(cached) != 1 || calls != 1 {
		t.Fatalf("expected cached session list with single API call, got len=%d calls=%d err=%v", len(cached), calls, err)
	}
}

func TestServiceHandleRawBytes(t *testing.T) {
	g, err := grammar.Embedded()
	if err != nil {
		t.Fatal(err)
	}
	sv := &Service{
		Machine: fakeMachine{},
		Grammar: g,
		Signals: map[string]Signal{
			"trial": func(sig json.RawMessage, pid int, aPID bool) ([]byte, error) {
				return encodeHandleJSON(struct {
					Code   int    `json:"code"`
					Output string `json:"output"`
					Extra  int    `json:"extra"`
				}{Code: grammar.OK, Output: "sig-ok", Extra: pid})
			},
		},
	}

	for _, raw := range [][]byte{nil, []byte(`[]`), []byte(`{bad`)} {
		out := sv.Handle(raw, 0, false)
		if !bytes.Contains(out, []byte(`"code":2`)) || !bytes.Contains(out, []byte("unreadable request")) {
			t.Fatalf("raw %q -> %s", string(raw), string(out))
		}
	}

	for _, tc := range []struct {
		v    string
		want string
	}{
		{`"1"`, "speaks protocol '1'"},
		{`true`, "speaks protocol True"},
		{`null`, "speaks protocol None"},
	} {
		out := sv.Handle([]byte(`{"v":`+tc.v+`,"command":"ping"}`), 0, false)
		if !bytes.Contains(out, []byte(tc.want)) {
			t.Fatalf("v=%s -> %s, want %s", tc.v, string(out), tc.want)
		}
	}

	sigOut := sv.Handle([]byte(`{"v":`+json.Number(string(rune('0'+g.Protocol))).String()+`,"command":"trial","signal":{"k":"v"}}`), 77, true)
	var parsed struct {
		V      int    `json:"v"`
		Code   int    `json:"code"`
		Output string `json:"output"`
		Extra  int    `json:"extra"`
	}
	if err := json.Unmarshal(sigOut, &parsed); err != nil {
		t.Fatalf("unmarshal signal reply: %v", err)
	}
	if parsed.V != g.Protocol || parsed.Code != grammar.OK || parsed.Output != "sig-ok" || parsed.Extra != 77 {
		t.Fatalf("unexpected signal reply: %+v", parsed)
	}
}

func TestServiceSignalRawReplyOrderingAndFallbacks(t *testing.T) {
	g, err := grammar.Embedded()
	if err != nil {
		t.Fatal(err)
	}
	sv := &Service{
		Machine: fakeMachine{},
		Grammar: g,
		Signals: map[string]Signal{
			"ordered": func(sig json.RawMessage, _ int, _ bool) ([]byte, error) {
				return []byte(`{"code":0,"output":"ok","zeta":1,"alpha":true,"html":"a<b>c"}`), nil
			},
			"boolcode": func(json.RawMessage, int, bool) ([]byte, error) {
				return []byte(`{"code":true,"output":null}`), nil
			},
			"empty": func(json.RawMessage, int, bool) ([]byte, error) {
				return nil, nil
			},
			"boom": func(json.RawMessage, int, bool) ([]byte, error) {
				panic("kaboom")
			},
		},
	}

	raw := sv.Handle([]byte(`{"v":`+json.Number(string(rune('0'+g.Protocol))).String()+`,"command":"ordered"}`), 0, false)
	want := `{"v":` + json.Number(string(rune('0'+g.Protocol))).String() + `,"code":0,"output":"ok","notes":[],"zeta":1,"alpha":true,"html":"a<b>c"}`
	if string(raw) != want {
		t.Fatalf("ordered = %s, want %s", string(raw), want)
	}

	boolOut := sv.Handle([]byte(`{"v":`+json.Number(string(rune('0'+g.Protocol))).String()+`,"command":"boolcode"}`), 0, false)
	wantBool := `{"v":` + json.Number(string(rune('0'+g.Protocol))).String() + `,"code":1,"output":"None","notes":[]}`
	if string(boolOut) != wantBool {
		t.Fatalf("boolcode = %s, want %s", string(boolOut), wantBool)
	}

	emptyOut := sv.Handle([]byte(`{"v":`+json.Number(string(rune('0'+g.Protocol))).String()+`,"command":"empty"}`), 0, false)
	wantEmpty := `{"v":` + json.Number(string(rune('0'+g.Protocol))).String() + `,"code":1,"output":"","notes":[]}`
	if string(emptyOut) != wantEmpty {
		t.Fatalf("empty = %s, want %s", string(emptyOut), wantEmpty)
	}

	boomOut := sv.Handle([]byte(`{"v":`+json.Number(string(rune('0'+g.Protocol))).String()+`,"command":"boom"}`), 0, false)
	if !bytes.Contains(boomOut, []byte(`"code":1`)) || !bytes.Contains(boomOut, []byte(`connector_error`)) {
		t.Fatalf("boom = %s", string(boomOut))
	}
}

func TestServiceSessionsLegacySkipInvalid(t *testing.T) {
	sv := &Service{
		API: func(method, path string, _ any, _ int64) (any, error) {
			return json.RawMessage(`{"sessions":[null,{},{"code":"ab12"},{"session_id":15,"code":"ok15"}]}`), nil
		},
	}
	sv.APIRaw = rawAPI(sv.API)
	got, err := sv.Sessions(0)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].SessionID != 15 || got[0].Code != "ok15" {
		t.Fatalf("unexpected sessions: %+v", got)
	}
}

func TestRoleLegacySessionResponse(t *testing.T) {
	g := &Operations{
		sid: 61,
		call: v3fake.Call(t, func(method, path string, body any) (any, error) {
			return json.RawMessage(`{"session_id":"61","role":"reviewer"}`), nil
		}),
	}
	g.raw = rawOf(g.call)
	out, err := g.role(A{"role": grammar.Str("reviewer")}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if out.Text != `ok role "reviewer"` {
		t.Fatalf("unexpected output: %q", out.Text)
	}
}
