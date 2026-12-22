package delivery

import (
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"odea/connector/internal/contract"
)

type fakeDelivery struct {
	depositedList []string
	msgs          []*contract.DeliveryMessage // `id` and `fil` of each drop-off
	alive         bool
	endDecided    bool // termination already decided by an action (not an observed death)
	closed        bool
	sid           int64
	failing       bool
	err           error // returned by Deliver when set
}

func (f *fakeDelivery) Deliver(t string, msg *contract.DeliveryMessage) error {
	if f.err != nil {
		return f.err
	}
	if f.failing {
		return contract.NewFailure("socket : ConnectionRefusedError")
	}
	f.depositedList = append(f.depositedList, t)
	f.msgs = append(f.msgs, msg)
	return nil
}
func (f *fakeDelivery) Pulse() (bool, string, bool) {
	return f.alive, "processus de session 4242 mort", f.endDecided
}
func (f *fakeDelivery) Refresh(contract.Signal) {}
func (f *fakeDelivery) Detail() string {
	return "par le connecteur de la machine, mode attesté bypass"
}
func (f *fakeDelivery) SessionID() int64 { return f.sid }
func (f *fakeDelivery) Close() error     { f.closed = true; return nil }

type fakeTool struct {
	name   string
	label  string
	opened []*fakeDelivery
	multi  bool
	// fields: contract.DeclarationFields, nil: the tool adds nothing (trials
	// of the welcome: TestWelcomeWitnesses).
	fields func(sig contract.Signal) contract.ToolFields
	// wokenKeys: contract.ConnectorWakeup (ZCode: a conversation the
	// connector spawned itself); nil or absent: no.
	wokenKeys map[string]bool
}

// WokenByConnector: contract.ConnectorWakeup.
func (o *fakeTool) WokenByConnector(key string) bool { return o.wokenKeys[key] }

func (o *fakeTool) Name() string      { return o.name }
func (o *fakeTool) ShortName() string { return o.name }
func (o *fakeTool) Label() string {
	if o.label != "" {
		return o.label
	}
	return o.name
}
func (o *fakeTool) AddFields(sig contract.Signal) contract.ToolFields {
	if o.fields != nil {
		return o.fields(sig)
	}
	return contract.ToolFields{}
}
func (o *fakeTool) DetectInstallation() (*contract.Installation, error) { return nil, nil }
func (o *fakeTool) LocalSession(r contract.SessionRef) (*contract.LocalSession, *contract.No) {
	return &contract.LocalSession{Tool: o.name, Key: r.SessionKey}, nil
}
func (o *fakeTool) Version(*contract.LocalSession) string { return "" }
func (o *fakeTool) OpenDelivery(s *contract.LocalSession, sig contract.Signal) (contract.Delivery, error) {
	l := &fakeDelivery{alive: true}
	o.opened = append(o.opened, l)
	return l, nil
}
func (o *fakeTool) DeliverCondition(*contract.LocalSession) string { return "" }
func (o *fakeTool) MultipleSessionsPerProcess() bool               { return o.multi }

func item(id int, thread int, topic string) json.RawMessage {
	b, _ := encodeJSON(map[string]any{
		"kind":   "message",
		"cursor": fmt.Sprintf("%d.0", id),
		"message": map[string]any{
			"id":         id,
			"thread":     map[string]any{"id": thread, "subject": topic},
			"author":     map[string]any{"handle": "emma"},
			"content":    "c",
			"created_at": "t",
		},
	})
	return b
}

func TestDelivererServeDepositAck(t *testing.T) {
	var calls []string
	var bodies []any
	var pages []any
	call := v3TimedCall(t, func(m, ch string, body any, _ time.Duration, session int64) (any, error) {
		b, _ := encodeJSON(body)
		calls = append(calls, m+" "+ch+" "+string(b))
		bodies = append(bodies, body)
		switch {
		case strings.HasSuffix(ch, "/livreur"):
			return map[string]any{"deliverer": "connector"}, nil
		case ch == "/api/v3/connector/wait":
			return map[string]any{
				"sessions": pages,
				"rejected": []any{map[string]any{"session_id": 99, "code": "ended"}},
			}, nil
		case ch == "/api/v3/connector/acks":
			return map[string]any{"acks": []any{map[string]any{"session_id": 61, "taken": true}}}, nil
		}
		return map[string]any{}, nil
	})
	o := &fakeTool{name: "claude-code"}
	m := fakeMachine{parents: map[int]int{999: 4242}}
	l := NewDeliverer(call, []contract.Tool{o}, m)
	r := l.Serve(map[string]any{"outil": "claude-code", "session_id": int64(61), "cle": "k1", "pid": 4242, "acces": "commande"}, 999, true)
	if r.Code != 0 || r.Output != "delivered par le connecteur de la machine, mode attesté bypass" {
		t.Fatalf("servir : %+v", r)
	}
	// without pid: refused (no "without pid" path)
	if r := l.Serve(map[string]any{"outil": "claude-code", "session_id": int64(62), "cle": "k2"}, 999, true); r.Refusal != "outside_session" {
		t.Errorf("sans pid : %+v", r)
	}
	pages = []any{map[string]any{"session_id": 61, "items": []any{item(10, 35, "S"), item(12, 35, "S")}}}
	if !l.OneTurn() {
		t.Fatal("rien demandé")
	}
	liv := o.opened[0]
	if len(liv.depositedList) != 2 || !strings.Contains(liv.depositedList[0], "\"S\"") || strings.Contains(liv.depositedList[1], "\"S\"") {
		t.Errorf("dépôts : %q", liv.depositedList)
	}
	// each message leaves with its number and its thread (the pointer of a
	// message the tool would cut).
	if len(liv.msgs) != 2 || liv.msgs[1] == nil || liv.msgs[1].ID != "12" || liv.msgs[1].Thread != "35" {
		t.Errorf("msg : %v", liv.msgs)
	}
	last := calls[len(calls)-1]
	lastBodyBytes, _ := encodeJSON(bodies[len(bodies)-1])
	var ackBody struct {
		Accuses []struct {
			SessionID int64  `json:"session_id"`
			Jusqua    string `json:"up_to"`
		} `json:"acks"`
	}
	_ = json.Unmarshal(lastBodyBytes, &ackBody)
	if !strings.HasPrefix(last, "POST /api/v3/connector/acks ") || len(ackBody.Accuses) != 1 ||
		ackBody.Accuses[0].SessionID != 61 || ackBody.Accuses[0].Jusqua != "12.0" {
		t.Errorf("accusé : %s", last)
	}
	// another key of the same process replaces the session (Claude) ...
	l.Serve(map[string]any{"outil": "claude-code", "session_id": int64(63), "cle": "k3", "pid": 4242}, 999, true)
	if !liv.closed || l.ServedOf(61) != nil {
		t.Error("même processus : l'ancienne session est remplacée")
	}
	// ... not for ZCode (one process, several sessions)
	z := &fakeTool{name: "zcode", multi: true}
	l.Tools["zcode"] = z
	l.Serve(map[string]any{"outil": "zcode", "session_id": int64(70), "cle": "sess_a", "pid": 4242}, 999, true)
	l.Serve(map[string]any{"outil": "zcode", "session_id": int64(71), "cle": "sess_b", "pid": 4242}, 999, true)
	if l.ServedOf(70) == nil || l.ServedOf(71) == nil {
		t.Error("ZCode : deux sessions du même processus servies")
	}
	// dead session: detached
	z.opened[0].alive = false
	calls = nil
	l.OnePulse()
	if l.ServedOf(70) != nil || len(calls) == 0 || !strings.HasPrefix(calls[0], "DELETE /api/v3/sessions/70") {
		t.Errorf("pouls : %v", calls)
	}
	// The reason of the pulse leaves with the detachment (said in the
	// threads).
	if len(calls) > 0 && !strings.Contains(calls[0], `"reason":"processus de session 4242 mort"`) {
		t.Errorf("motif : %q", calls[0])
	}
}

// TestDropByKeyWithoutDetaching: a clean detachment, the original
// race being between two concurrent detachments for the same end (one
// through the reported action, the other through the pulse) — a "a quitté le
// fil" that arrived before the "terminée" of the action's report.
func TestDropByKeyWithoutDetaching(t *testing.T) {
	var calls []string
	call := v3TimedCall(t, func(m, ch string, body any, _ time.Duration, session int64) (any, error) {
		calls = append(calls, m+" "+ch)
		return map[string]any{}, nil
	})
	o := &fakeTool{name: "zcode", multi: true}
	m := fakeMachine{parents: map[int]int{999: 4242}}
	l := NewDeliverer(call, []contract.Tool{o}, m)
	l.Serve(map[string]any{"outil": "zcode", "session_id": int64(84), "cle": "sess_a", "pid": 4242}, 999, true)
	if l.ServedOf(84) == nil {
		t.Fatal("session 84 pas servie")
	}
	if !l.DropByKey("zcode", "sess_a", "fin rendue par l'action 13") {
		t.Fatal("LacherParCle : rien relâché")
	}
	if l.ServedOf(84) != nil {
		t.Error("session 84 toujours servie après LacherParCle")
	}
	for _, a := range calls {
		if strings.HasPrefix(a, "DELETE") {
			t.Errorf("détachement en double : %q (le rendu de l'action le fait déjà côté serveur)", a)
		}
	}
	// Idempotent: a pulse that would see the same end afterwards does not
	// detach a second time (session already closed).
	calls = nil
	l.OnePulse()
	for _, a := range calls {
		if strings.HasPrefix(a, "DELETE") {
			t.Errorf("pouls après LacherParCle : détachement en double : %q", a)
		}
	}
	// Unknown key: nothing to release, without panic.
	if l.DropByKey("zcode", "pas-une-cle", "x") {
		t.Error("LacherParCle sur une clé inconnue : devrait rendre faux")
	}
}

// TestPulseDecidedEndDoesNotDetach: the pulse itself applies the
// rule, not only DropByKey — it reproduces the real race (the pulse
// passes DURING Finish(), before the action is reported, so before any
// call to DropByKey). Pulse() returning endDecided=true (3rd value) must
// never cause a DELETE; only a death observed on its own (endDecided false)
// is detached.
func TestPulseDecidedEndDoesNotDetach(t *testing.T) {
	var calls []string
	call := v3TimedCall(t, func(m, ch string, body any, _ time.Duration, session int64) (any, error) {
		calls = append(calls, m+" "+ch)
		return map[string]any{}, nil
	})
	o := &fakeTool{name: "zcode", multi: true}
	m := fakeMachine{parents: map[int]int{999: 4242}}
	l := NewDeliverer(call, []contract.Tool{o}, m)

	// Terminated by Odea (an action being reported): no DELETE.
	l.Serve(map[string]any{"outil": "zcode", "session_id": int64(84), "cle": "sess_a", "pid": 4242}, 999, true)
	o.opened[0].alive = false
	o.opened[0].endDecided = true
	calls = nil
	l.OnePulse()
	if l.ServedOf(84) != nil {
		t.Error("session 84 toujours servie après le pouls (fin décidée)")
	}
	for _, a := range calls {
		if strings.HasPrefix(a, "DELETE") {
			t.Errorf("fin décidée par Odea : détachée par le pouls à tort (%q)", a)
		}
	}

	// Died on its own (process gone, no action): still detached.
	l.Serve(map[string]any{"outil": "zcode", "session_id": int64(85), "cle": "sess_b", "pid": 4242}, 999, true)
	o.opened[1].alive = false
	o.opened[1].endDecided = false
	calls = nil
	l.OnePulse()
	if l.ServedOf(85) != nil || len(calls) == 0 || !strings.HasPrefix(calls[0], "DELETE /api/v3/sessions/85") {
		t.Errorf("morte seule : devrait être détachée : %v", calls)
	}
}

// TestConnectorWakeupListenRequest: the session of a tool with
// contract.ConnectorWakeup (ZCode: a conversation spawned by the
// connector, restarted by it — no watch, it listens) is "ecoute": true in
// Request, without an idle watch held (WatchUp nil here).
func TestConnectorWakeupListenRequest(t *testing.T) {
	o := &fakeTool{name: "zcode", multi: true, wokenKeys: map[string]bool{"sess_lancee": true}}
	m := fakeMachine{parents: map[int]int{999: 4242}}
	call := v3TimedCall(t, func(string, string, any, time.Duration, int64) (any, error) { return map[string]any{}, nil })
	l := NewDeliverer(call, []contract.Tool{o}, m)
	if _, err := l.serve(contract.Signal{Tool: "zcode", SessionID: 80, Key: "sess_lancee", PID: 4242, WithPID: true}, 999, true, false); err != nil {
		t.Fatalf("servir : %v", err)
	}
	s := l.ServedByKey("zcode", "sess_lancee")
	if s == nil {
		t.Fatal("session non servie")
	}
	if d := l.Request(s); !d.Listening {
		t.Errorf("écoute attendue (ReveilDuConnecteur) : %+v", d)
	}
	if o.WokenByConnector("sess_autre") {
		t.Error("une autre clé ne devrait pas être tenue pour relancée")
	}
}

// refusingTool: a fakeTool whose LocalSession refuses (a Claude session
// absent from the registry of the living, for example).
type refusingTool struct {
	*fakeTool
}

func (o *refusingTool) LocalSession(r contract.SessionRef) (*contract.LocalSession, *contract.No) {
	return nil, &contract.No{Reason: "session absente du registre local ~/.claude/sessions (processus introuvable)"}
}

// TestResumePendingStaysWakeable: a resumption line
// refused "session_introuvable" is not thrown away when the tool says the
// conversation can be woken by the connector (dead Claude Code, the
// connector will restart it); unknown to it, it is thrown away as before.
func TestResumePendingStaysWakeable(t *testing.T) {
	call := v3TimedCall(t, func(string, string, any, time.Duration, int64) (any, error) { return map[string]any{}, nil })
	o := &refusingTool{&fakeTool{name: "claude-code", wokenKeys: map[string]bool{"cse_morte": true}}}
	l := NewDeliverer(call, []contract.Tool{o}, fakeMachine{})
	l.File = filepath.Join(t.TempDir(), "etat.json")
	l.mu.Lock()
	l.toResume = []persistedEntry{
		entryFromRawObject(map[string]json.RawMessage{
			"tool": json.RawMessage(`"claude-code"`), "session_id": json.RawMessage(`61`), "key": json.RawMessage(`"cse_morte"`),
		}),
		entryFromRawObject(map[string]json.RawMessage{
			"tool": json.RawMessage(`"claude-code"`), "session_id": json.RawMessage(`62`), "key": json.RawMessage(`"cse_bureau"`),
		}),
	}
	l.mu.Unlock()
	if r := l.ResumePending(); len(r) != 0 {
		t.Fatalf("reprises : %v", r)
	}
	l.mu.Lock()
	remainingList := append([]persistedEntry(nil), l.toResume...)
	l.mu.Unlock()
	if len(remainingList) != 1 || remainingList[0].Key != "cse_morte" {
		t.Errorf("la ligne réveillable seule doit rester : %v", remainingList)
	}
}

// TestExcludedToolSessionsComeBack: excluding a tool stops serving its open sessions
// without detaching them; allowing it again serves them, a restart in between included.
func TestExcludedToolSessionsComeBack(t *testing.T) {
	var calls []string
	call := v3TimedCall(t, func(m, ch string, _ any, _ time.Duration, _ int64) (any, error) {
		calls = append(calls, m+" "+ch)
		return map[string]any{}, nil
	})
	file := filepath.Join(t.TempDir(), "state.json")
	excluded := false
	start := func() *Deliverer {
		l := NewDeliverer(call, []contract.Tool{&fakeTool{name: "zcode", multi: true}}, fakeMachine{parents: map[int]int{999: 4242}})
		l.File = file
		l.ToolState = func(string) string {
			if excluded {
				return "excluded"
			}
			return "confirmed"
		}
		return l
	}
	l := start()
	if _, err := l.serve(contract.Signal{Tool: "zcode", SessionID: 80, WithSessionID: true, Key: "sess_a", PID: 4242, WithPID: true}, 999, true, false); err != nil {
		t.Fatalf("serve: %v", err)
	}
	calls = nil
	excluded = true
	l.OnePulse()
	l.ResumePending()
	if l.ServedOf(80) != nil || len(l.toResume) != 1 {
		t.Fatalf("excluded: served=%v pending=%v", l.ServedOf(80), l.toResume)
	}
	restarted := start()
	restarted.Resume()
	if restarted.ServedOf(80) != nil || len(restarted.toResume) != 1 {
		t.Fatalf("restarted while excluded: pending=%v", restarted.toResume)
	}
	for _, c := range calls {
		if strings.HasPrefix(c, "DELETE") {
			t.Errorf("detached: %s", c)
		}
	}
	excluded = false
	for name, d := range map[string]*Deliverer{"same run": l, "after a restart": restarted} {
		d.ResumePending()
		if d.ServedOf(80) == nil || len(d.toResume) != 0 {
			t.Errorf("%s: not served again, pending=%v", name, d.toResume)
		}
	}
}

type serveTestReply struct {
	Code    int
	Output  string
	Served  bool
	Refusal string
}

// Serve (trial): hands a session over to the deliverer as the welcome of a
// hook shim does. Returns `{code, sortie, servie}` and, when refused,
// `refus`.
func (l *Deliverer) Serve(raw any, peerPID int, aPID bool) serveTestReply {
	sig, err := ReadSignal(raw)
	line := ""
	if err == nil {
		line, err = l.serve(sig, peerPID, aPID, false)
	}
	var rl *DeliveryRefusal
	if errors.As(err, &rl) {
		l.journal(fmt.Sprintf("livraison refusée : %s (%s)", rl.Code, rl.Why))
		return serveTestReply{Code: 1, Output: "refus " + rl.Code + " : " + rl.Why, Served: false, Refusal: rl.Code}
	}
	if err != nil {
		return serveTestReply{Code: 1, Output: "refus erreur_connecteur : " + fmt.Sprintf("%T", err), Served: false,
			Refusal: "erreur_connecteur"}
	}
	return serveTestReply{Code: 0, Output: line, Served: true}
}
