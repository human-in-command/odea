package delivery

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"odea/connector/internal/api"
	"odea/connector/internal/contract"
	"odea/connector/internal/pyjson"
)

type persistFakeCall struct {
	pages         []any
	acks          []map[string]any
	ackErr        error
	ackTaken      bool
	ackCode       string
	ackCause      string
	omitAckSids   map[int64]bool
	deliveryErr   error
	onAckInFlight func()
	onWait        func()
}

func (c *persistFakeCall) call(method, path string, body any, _ time.Duration, _ int64) (any, error) {
	switch {
	case strings.HasPrefix(path, "/api/v3/connector/sessions/") && strings.HasSuffix(path, "/delivery"):
		if c.deliveryErr != nil {
			return nil, c.deliveryErr
		}
		return pyjson.O("deliverer", "connector"), nil
	case path == "/api/v3/connector/wait":
		if c.onWait != nil {
			c.onWait()
		}
		return pyjson.O("sessions", c.pages, "rejected", []any{}), nil
	case path == "/api/v3/connector/acks":
		if c.onAckInFlight != nil {
			c.onAckInFlight()
		}
		if c.ackErr != nil {
			return nil, c.ackErr
		}
		var out []any
		for _, a := range pyjson.List(pyjson.Obj(body).Get("acks")) {
			ao := pyjson.Obj(a)
			sid, _ := pyjson.Int(ao.Get("session_id"))
			c.acks = append(c.acks, map[string]any{
				"session_id": sid,
				"up_to":      pyjson.Str(ao.Get("up_to")),
			})
			if c.omitAckSids[sid] {
				continue
			}
			res := pyjson.O("session_id", sid, "taken", c.ackTaken)
			if !c.ackTaken && c.ackCode != "" {
				res.Set("code", c.ackCode)
				res.Set("cause", c.ackCause)
			}
			out = append(out, res)
		}
		return pyjson.O("acks", out), nil
	}
	return pyjson.New(), nil
}

func readStateFile(t *testing.T, path string) map[string]any {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	var out map[string]any
	dec := json.NewDecoder(strings.NewReader(string(b)))
	dec.UseNumber()
	if err := dec.Decode(&out); err != nil {
		t.Fatalf("decode %s: %v", path, err)
	}
	return out
}

func stateSessions(t *testing.T, path string) []map[string]any {
	t.Helper()
	raw := readStateFile(t, path)
	items, ok := raw["sessions"].([]any)
	if !ok {
		t.Fatalf("missing sessions array in %s: %#v", path, raw)
	}
	out := make([]map[string]any, 0, len(items))
	for _, x := range items {
		m, ok := x.(map[string]any)
		if !ok {
			t.Fatalf("non-object session entry: %#v", x)
		}
		out = append(out, m)
	}
	return out
}

type enteringAckTool struct {
	fakeTool
	ackOnInput bool
	created    []*enteringDelivery
}

func (o *enteringAckTool) Listening() bool  { return true }
func (o *enteringAckTool) AckOnInput() bool { return o.ackOnInput }
func (o *enteringAckTool) ReplyFooter() bool {
	return false
}
func (o *enteringAckTool) OpenDelivery(s *contract.LocalSession, sig contract.Signal) (contract.Delivery, error) {
	d := &enteringDelivery{fakeDelivery: fakeDelivery{alive: true}}
	o.created = append(o.created, d)
	return d, nil
}

func TestPersistedPendingAckAckOnInputSurvivesRestart(t *testing.T) {
	stateFile := filepath.Join(t.TempDir(), "livraisons.json")
	c := &persistFakeCall{ackErr: errors.New("odea offline"), ackTaken: true}
	tool1 := &enteringAckTool{fakeTool: fakeTool{name: "claude-code"}, ackOnInput: true}
	mach := fakeMachine{parents: map[int]int{999: 4242}}
	now := 1000.0

	l1 := NewDeliverer(c.call, []contract.Tool{tool1}, mach)
	l1.File = stateFile
	l1.Clock = func() float64 { return now }
	if _, err := l1.serve(contract.Signal{Tool: "claude-code", SessionID: 61, WithSessionID: true, Key: "k1", PID: 4242, WithPID: true}, 999, true, false); err != nil {
		t.Fatalf("serve: %v", err)
	}

	c.pages = []any{pyjson.O("session_id", 61, "items", []any{item(10, 35, "S")})}
	l1.OneTurn()
	if len(tool1.created[0].depositedList) != 1 {
		t.Fatalf("expected 1 deposit before restart, got %d", len(tool1.created[0].depositedList))
	}

	// Message entered the session, /acks failed.
	tool1.created[0].entered = []string{"10"}
	if !l1.CollectEntries() {
		t.Fatal("CollectEntries expected true")
	}
	l1.SendAcks()

	sessions := stateSessions(t, stateFile)
	if len(sessions) != 1 || sessions[0]["to_ack"] != "10.0" || !reflect.DeepEqual(sessions[0]["acking"], []any{"10"}) {
		t.Fatalf("persisted state after CollectEntries: %#v", sessions)
	}

	// Restart connector on the same state file while /acks fails once more and /wait replays msg 10.
	tool2 := &enteringAckTool{fakeTool: fakeTool{name: "claude-code"}, ackOnInput: true}
	l2 := NewDeliverer(c.call, []contract.Tool{tool2}, mach)
	l2.File = stateFile
	l2.Clock = func() float64 { return now }
	if resumed := l2.Resume(); !reflect.DeepEqual(resumed, []int64{61}) {
		t.Fatalf("Resume = %v, want [61]", resumed)
	}
	s2 := l2.ServedOf(61)
	if s2 == nil || s2.toAck != "10.0" || !s2.acking["10"] {
		t.Fatalf("resumed session missing pending ack: %+v", s2)
	}

	// First turn after restart: /acks still failing, /wait replays msg 10 -> must NOT re-deliver.
	l2.OneTurn()
	if len(tool2.created[0].depositedList) != 0 {
		t.Fatalf("duplicate delivery after restart while ack deferred: %d", len(tool2.created[0].depositedList))
	}

	// Odea recovers: next turn sends ack before /wait and clears memory + disk.
	now += EntriesS
	c.ackErr = nil
	c.pages = nil
	l2.OneTurn()

	if len(c.acks) != 1 || c.acks[0]["up_to"] != "10.0" {
		t.Fatalf("acks sent = %#v, want up_to 10.0", c.acks)
	}
	if s2.toAck != "" || len(s2.acking) != 0 {
		t.Fatalf("pending ack not cleared: toAck=%q acking=%v", s2.toAck, s2.acking)
	}
	sessions = stateSessions(t, stateFile)
	if _, hasToAck := sessions[0]["to_ack"]; hasToAck {
		t.Fatalf("to_ack still on disk after confirmation: %#v", sessions[0])
	}
	if _, hasAcking := sessions[0]["acking"]; hasAcking {
		t.Fatalf("acking still on disk after confirmation: %#v", sessions[0])
	}
}

func TestPersistedPendingAckNonAckToolSurvivesRestartAndGuardsWait(t *testing.T) {
	stateFile := filepath.Join(t.TempDir(), "livraisons.json")
	c := &persistFakeCall{ackErr: errors.New("odea offline"), ackTaken: true}
	tool1 := &enteringAckTool{fakeTool: fakeTool{name: "codex"}, ackOnInput: false}
	mach := fakeMachine{parents: map[int]int{999: 4242}}
	now := 1000.0

	l1 := NewDeliverer(c.call, []contract.Tool{tool1}, mach)
	l1.File = stateFile
	l1.Clock = func() float64 { return now }
	if _, err := l1.serve(contract.Signal{Tool: "codex", SessionID: 71, WithSessionID: true, Key: "k1", PID: 4242, WithPID: true}, 999, true, false); err != nil {
		t.Fatalf("serve: %v", err)
	}

	c.pages = []any{pyjson.O("session_id", 71, "items", []any{item(10, 35, "S")})}
	l1.OneTurn()
	if len(tool1.created[0].depositedList) != 1 {
		t.Fatalf("expected 1 deposit, got %d", len(tool1.created[0].depositedList))
	}

	sessions := stateSessions(t, stateFile)
	if len(sessions) != 1 || sessions[0]["to_ack"] != "10.0" || !reflect.DeepEqual(sessions[0]["acking"], []any{"10"}) {
		t.Fatalf("persisted state for !ack tool: %#v", sessions)
	}

	// Restart while /acks still fails once and /wait still replays msg 10.
	tool2 := &enteringAckTool{fakeTool: fakeTool{name: "codex"}, ackOnInput: false}
	l2 := NewDeliverer(c.call, []contract.Tool{tool2}, mach)
	l2.File = stateFile
	l2.Clock = func() float64 { return now }
	l2.Resume()

	l2.OneTurn()
	if len(tool2.created[0].depositedList) != 0 {
		t.Fatalf("!ack tool delivered duplicate after restart: %d", len(tool2.created[0].depositedList))
	}

	now += EntriesS
	c.ackErr = nil
	c.pages = nil
	l2.OneTurn()

	s2 := l2.ServedOf(71)
	if len(c.acks) != 1 || c.acks[0]["up_to"] != "10.0" {
		t.Fatalf("acks = %#v", c.acks)
	}
	if s2.toAck != "" || len(s2.acking) != 0 {
		t.Fatalf("pending ack not cleared: toAck=%q acking=%v", s2.toAck, s2.acking)
	}
	sessions = stateSessions(t, stateFile)
	if _, ok := sessions[0]["to_ack"]; ok {
		t.Fatalf("to_ack remained on disk: %#v", sessions[0])
	}
}

func TestRefusedAckAfterRestartIsDropped(t *testing.T) {
	stateFile := filepath.Join(t.TempDir(), "livraisons.json")
	seed := pyjson.DumpsAscii(pyjson.O("version", 1, "sessions", []any{
		pyjson.O("tool", "claude-code", "session_id", 61, "key", "k1", "pid", 4242, "to_ack", "10.0", "acking", []string{"10"}),
	}))
	if err := os.WriteFile(stateFile, []byte(seed), 0o600); err != nil {
		t.Fatal(err)
	}

	c := &persistFakeCall{ackTaken: false, ackCode: "session_ended", ackCause: "ended"}
	tool := &enteringAckTool{fakeTool: fakeTool{name: "claude-code"}, ackOnInput: true}
	l := NewDeliverer(c.call, []contract.Tool{tool}, fakeMachine{})
	l.File = stateFile
	l.Resume()
	l.OneTurn()

	s := l.ServedOf(61)
	if s.toAck != "" || len(s.acking) != 0 {
		t.Fatalf("refused ack stayed in memory: toAck=%q acking=%v", s.toAck, s.acking)
	}
	sessions := stateSessions(t, stateFile)
	if _, ok := sessions[0]["to_ack"]; ok {
		t.Fatalf("refused ack stayed on disk: %#v", sessions[0])
	}
}

func TestIdempotentResendAfterCrashBeforePersist(t *testing.T) {
	stateFile := filepath.Join(t.TempDir(), "livraisons.json")
	seed := pyjson.DumpsAscii(pyjson.O("version", 1, "sessions", []any{
		pyjson.O("tool", "claude-code", "session_id", 61, "key", "k1", "pid", 4242, "to_ack", "10.0", "acking", []string{"10"}),
	}))
	if err := os.WriteFile(stateFile, []byte(seed), 0o600); err != nil {
		t.Fatal(err)
	}

	c := &persistFakeCall{ackTaken: true, pages: nil}
	tool := &enteringAckTool{fakeTool: fakeTool{name: "claude-code"}, ackOnInput: true}
	l := NewDeliverer(c.call, []contract.Tool{tool}, fakeMachine{})
	l.File = stateFile
	l.Resume()
	l.OneTurn()

	s := l.ServedOf(61)
	if s.toAck != "" || len(s.acking) != 0 || len(tool.created[0].depositedList) != 0 {
		t.Fatalf("unexpected state: toAck=%q acking=%v deposits=%d", s.toAck, s.acking, len(tool.created[0].depositedList))
	}
	sessions := stateSessions(t, stateFile)
	if _, ok := sessions[0]["to_ack"]; ok {
		t.Fatalf("to_ack remained on disk: %#v", sessions[0])
	}
}

func TestPendingAckPreservedAcrossToResumeDeferral(t *testing.T) {
	t.Run("unreachable during ResumePending", func(t *testing.T) {
		stateFile := filepath.Join(t.TempDir(), "livraisons.json")
		seed := pyjson.DumpsAscii(pyjson.O("version", 1, "sessions", []any{
			pyjson.O("tool", "claude-code", "session_id", 61, "key", "k1", "pid", 4242, "to_ack", "10.0", "acking", []string{"10"}),
		}))
		if err := os.WriteFile(stateFile, []byte(seed), 0o600); err != nil {
			t.Fatal(err)
		}

		c := &persistFakeCall{
			deliveryErr: &api.Refusal{Code: 503, ErrorName: "http_503"},
			ackTaken:    true,
		}
		tool := &enteringAckTool{fakeTool: fakeTool{name: "claude-code"}, ackOnInput: true}
		l := NewDeliverer(c.call, []contract.Tool{tool}, fakeMachine{})
		l.File = stateFile

		l.Resume()
		l.ResumePending()
		if l.ServedOf(61) != nil {
			t.Fatal("session should not be served while Odea returns 503")
		}
		sessions := stateSessions(t, stateFile)
		if len(sessions) != 1 || sessions[0]["to_ack"] != "10.0" || !reflect.DeepEqual(sessions[0]["acking"], []any{"10"}) {
			t.Fatalf("to_ack lost during 503 deferral: %#v", sessions)
		}

		c.deliveryErr = nil
		if resumed := l.ResumePending(); !reflect.DeepEqual(resumed, []int64{61}) {
			t.Fatalf("ResumePending after recovery = %v", resumed)
		}
		l.OneTurn()
		if len(c.acks) != 1 || c.acks[0]["up_to"] != "10.0" {
			t.Fatalf("acks = %#v", c.acks)
		}
		sessions = stateSessions(t, stateFile)
		if _, ok := sessions[0]["to_ack"]; ok {
			t.Fatalf("to_ack remained after ack confirmed: %#v", sessions[0])
		}
	})

	t.Run("excluded tool and restart", func(t *testing.T) {
		stateFile := filepath.Join(t.TempDir(), "livraisons.json")
		c := &persistFakeCall{ackErr: errors.New("offline"), ackTaken: true}
		excluded := false
		start := func() *Deliverer {
			tool := &enteringAckTool{fakeTool: fakeTool{name: "zcode", multi: true}, ackOnInput: true}
			l := NewDeliverer(c.call, []contract.Tool{tool}, fakeMachine{parents: map[int]int{999: 4242}})
			l.File = stateFile
			l.ToolState = func(string) string {
				if excluded {
					return "excluded"
				}
				return "confirmed"
			}
			return l
		}

		l1 := start()
		if _, err := l1.serve(contract.Signal{Tool: "zcode", SessionID: 80, WithSessionID: true, Key: "sess_a", PID: 4242, WithPID: true}, 999, true, false); err != nil {
			t.Fatalf("serve: %v", err)
		}
		c.pages = []any{pyjson.O("session_id", 80, "items", []any{item(10, 35, "S")})}
		l1.OneTurn()
		tool1 := l1.Tools["zcode"].(*enteringAckTool)
		tool1.created[0].entered = []string{"10"}
		l1.CollectEntries()

		excluded = true
		l1.OnePulse()
		l1.ResumePending()

		sessions := stateSessions(t, stateFile)
		if len(sessions) != 1 || sessions[0]["to_ack"] != "10.0" || !reflect.DeepEqual(sessions[0]["acking"], []any{"10"}) {
			t.Fatalf("to_ack lost on exclude: %#v", sessions)
		}

		l2 := start()
		l2.Resume()
		excluded = false
		c.ackErr = nil
		c.pages = nil
		l2.ResumePending()
		l2.OneTurn()

		if len(c.acks) != 1 || c.acks[0]["up_to"] != "10.0" {
			t.Fatalf("acks = %#v", c.acks)
		}
		sessions = stateSessions(t, stateFile)
		if _, ok := sessions[0]["to_ack"]; ok {
			t.Fatalf("to_ack remained after ack: %#v", sessions[0])
		}
	})

	t.Run("hook shim re-declares before ResumePending", func(t *testing.T) {
		stateFile := filepath.Join(t.TempDir(), "livraisons.json")
		seed := pyjson.DumpsAscii(pyjson.O("version", 1, "sessions", []any{
			pyjson.O("tool", "claude-code", "session_id", 61, "key", "k1", "pid", 4242, "to_ack", "10.0", "acking", []string{"10"}),
		}))
		if err := os.WriteFile(stateFile, []byte(seed), 0o600); err != nil {
			t.Fatal(err)
		}

		c := &persistFakeCall{deliveryErr: &api.Refusal{Code: 503, ErrorName: "http_503"}, ackTaken: true}
		tool := &enteringAckTool{fakeTool: fakeTool{name: "claude-code"}, ackOnInput: true}
		l := NewDeliverer(c.call, []contract.Tool{tool}, fakeMachine{parents: map[int]int{999: 4242}})
		l.File = stateFile
		l.Resume()

		c.deliveryErr = nil
		if _, err := l.serve(contract.Signal{Tool: "claude-code", SessionID: 61, WithSessionID: true, Key: "k1", PID: 4242, WithPID: true}, 999, true, false); err != nil {
			t.Fatalf("hook shim serve: %v", err)
		}
		s := l.ServedOf(61)
		if s == nil || s.toAck != "10.0" || !s.acking["10"] {
			t.Fatalf("pending ack not restored on hook shim re-declare: %+v", s)
		}
		l.mu.Lock()
		remaining := len(l.toResume)
		l.mu.Unlock()
		if remaining != 0 {
			t.Fatalf("consumed toResume entry still present: %d", remaining)
		}
	})
}

func TestShutdownFlushesEnteredAndPersists(t *testing.T) {
	stateFile := filepath.Join(t.TempDir(), "livraisons.json")
	c := &persistFakeCall{ackTaken: true}
	tool1 := &enteringAckTool{fakeTool: fakeTool{name: "claude-code"}, ackOnInput: true}
	mach := fakeMachine{parents: map[int]int{999: 4242}}

	l1 := NewDeliverer(c.call, []contract.Tool{tool1}, mach)
	l1.File = stateFile
	if _, err := l1.serve(contract.Signal{Tool: "claude-code", SessionID: 61, WithSessionID: true, Key: "k1", PID: 4242, WithPID: true}, 999, true, false); err != nil {
		t.Fatalf("serve: %v", err)
	}
	s1 := l1.ServedOf(61)
	l1.Deposit(s1, []any{item(10, 35, "S")})
	tool1.created[0].entered = []string{"10"}
	l1.Shutdown()

	if !tool1.created[0].closed {
		t.Fatal("Shutdown did not close delivery")
	}
	sessions := stateSessions(t, stateFile)
	if len(sessions) != 1 || sessions[0]["to_ack"] != "10.0" || !reflect.DeepEqual(sessions[0]["acking"], []any{"10"}) {
		t.Fatalf("Shutdown did not flush Entered and persist: %#v", sessions)
	}

	tool2 := &enteringAckTool{fakeTool: fakeTool{name: "claude-code"}, ackOnInput: true}
	l2 := NewDeliverer(c.call, []contract.Tool{tool2}, mach)
	l2.File = stateFile
	l2.Resume()
	l2.OneTurn()
	if len(c.acks) != 1 || c.acks[0]["up_to"] != "10.0" {
		t.Fatalf("acks after Shutdown/Resume = %#v", c.acks)
	}
}

func TestOlderStateMigrationAndCorruptPendingAcks(t *testing.T) {
	t.Run("v1 without pending ack fields", func(t *testing.T) {
		stateFile := filepath.Join(t.TempDir(), "livraisons.json")
		seed := pyjson.DumpsAscii(pyjson.O("version", 1, "sessions", []any{
			pyjson.O("tool", "claude-code", "session_id", 61, "key", "k1", "pid", 4242),
		}))
		if err := os.WriteFile(stateFile, []byte(seed), 0o600); err != nil {
			t.Fatal(err)
		}
		c := &persistFakeCall{ackTaken: true}
		tool := &enteringAckTool{fakeTool: fakeTool{name: "claude-code"}, ackOnInput: true}
		l := NewDeliverer(c.call, []contract.Tool{tool}, fakeMachine{})
		l.File = stateFile
		if resumed := l.Resume(); !reflect.DeepEqual(resumed, []int64{61}) {
			t.Fatalf("Resume = %v", resumed)
		}
		s := l.ServedOf(61)
		if s.toAck != "" || len(s.acking) != 0 {
			t.Fatalf("unexpected pending ack: %q %v", s.toAck, s.acking)
		}
	})

	t.Run("legacy French keys rewritten in English", func(t *testing.T) {
		stateFile := filepath.Join(t.TempDir(), "livraisons.json")
		seed := pyjson.DumpsAscii(pyjson.O("version", 1, "sessions", []any{
			pyjson.O("outil", "claude-code", "session_id", 61, "cle", "k1", "pid", 4242, "acces", "commande"),
		}))
		if err := os.WriteFile(stateFile, []byte(seed), 0o600); err != nil {
			t.Fatal(err)
		}
		c := &persistFakeCall{ackTaken: true}
		tool := &enteringAckTool{fakeTool: fakeTool{name: "claude-code"}, ackOnInput: true}
		l := NewDeliverer(c.call, []contract.Tool{tool}, fakeMachine{})
		l.File = stateFile
		if resumed := l.Resume(); !reflect.DeepEqual(resumed, []int64{61}) {
			t.Fatalf("Resume = %v", resumed)
		}
		sessions := stateSessions(t, stateFile)
		if sessions[0]["tool"] != "claude-code" || sessions[0]["key"] != "k1" {
			t.Fatalf("legacy keys not normalized: %#v", sessions[0])
		}
		if _, hasOld := sessions[0]["outil"]; hasOld {
			t.Fatalf("legacy key survived rewrite: %#v", sessions[0])
		}
	})

	for _, tc := range []struct {
		name  string
		entry *pyjson.Object
	}{
		{
			name:  "invalid to_ack clears orphan acking",
			entry: pyjson.O("tool", "claude-code", "session_id", 61, "key", "k1", "pid", 4242, "to_ack", "bad", "acking", []string{"10"}),
		},
		{
			name:  "missing to_ack clears orphan acking",
			entry: pyjson.O("tool", "claude-code", "session_id", 61, "key", "k1", "pid", 4242, "acking", []string{"10", ""}),
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stateFile := filepath.Join(t.TempDir(), "livraisons.json")
			seed := pyjson.DumpsAscii(pyjson.O("version", 1, "sessions", []any{tc.entry}))
			if err := os.WriteFile(stateFile, []byte(seed), 0o600); err != nil {
				t.Fatal(err)
			}
			c := &persistFakeCall{ackTaken: true}
			tool := &enteringAckTool{fakeTool: fakeTool{name: "claude-code"}, ackOnInput: true}
			l := NewDeliverer(c.call, []contract.Tool{tool}, fakeMachine{})
			l.File = stateFile
			if resumed := l.Resume(); !reflect.DeepEqual(resumed, []int64{61}) {
				t.Fatalf("Resume = %v", resumed)
			}
			s := l.ServedOf(61)
			if s.toAck != "" || len(s.acking) != 0 {
				t.Fatalf("orphan acking not cleared: toAck=%q acking=%v", s.toAck, s.acking)
			}
			l.Deposit(s, []any{item(10, 35, "S")})
			if len(tool.created[0].depositedList) != 1 {
				t.Fatalf("msg 10 suppressed by corrupt acking: %d writes", len(tool.created[0].depositedList))
			}
			sessions := stateSessions(t, stateFile)
			if _, ok := sessions[0]["to_ack"]; ok {
				t.Fatalf("invalid to_ack stayed on disk: %#v", sessions[0])
			}
			if _, ok := sessions[0]["acking"]; ok {
				t.Fatalf("orphan acking stayed on disk: %#v", sessions[0])
			}
		})
	}
}

func TestSessionIDChangeClearsOldReceipts(t *testing.T) {
	stateFile := filepath.Join(t.TempDir(), "livraisons.json")
	c := &persistFakeCall{ackTaken: true}
	tool := &enteringAckTool{fakeTool: fakeTool{name: "claude-code"}, ackOnInput: true}
	mach := fakeMachine{parents: map[int]int{999: 4242}}
	l := NewDeliverer(c.call, []contract.Tool{tool}, mach)
	l.File = stateFile

	if _, err := l.serve(contract.Signal{Tool: "claude-code", SessionID: 61, WithSessionID: true, Key: "k1", PID: 4242, WithPID: true}, 999, true, false); err != nil {
		t.Fatalf("serve 61: %v", err)
	}
	s := l.ServedOf(61)
	l.Deposit(s, []any{item(10, 35, "S"), item(11, 35, "S")})
	tool.created[0].entered = []string{"10"}
	l.CollectEntries()
	l.mu.Lock()
	s.acked = map[string]int64{"9": 1}
	l.mu.Unlock()

	if _, err := l.serve(contract.Signal{Tool: "claude-code", SessionID: 62, WithSessionID: true, Key: "k1", PID: 4242, WithPID: true}, 999, true, false); err != nil {
		t.Fatalf("serve 62: %v", err)
	}
	sNew := l.ServedOf(62)
	if sNew == nil || sNew.toAck != "" || len(sNew.acking) != 0 || len(sNew.entries) != 0 || len(sNew.acked) != 0 {
		t.Fatalf("old receipts leaked to new session ID: %+v", sNew)
	}
	sessions := stateSessions(t, stateFile)
	if len(sessions) != 1 || sessions[0]["session_id"].(json.Number).String() != "62" {
		t.Fatalf("unexpected sessions on disk: %#v", sessions)
	}
	if _, ok := sessions[0]["to_ack"]; ok {
		t.Fatalf("old to_ack persisted for new session ID: %#v", sessions[0])
	}
}

func TestPartialAcksResponseAndConcurrentCollectEntries(t *testing.T) {
	t.Run("partial acks response keeps omitted session", func(t *testing.T) {
		stateFile := filepath.Join(t.TempDir(), "livraisons.json")
		c := &persistFakeCall{ackTaken: true, omitAckSids: map[int64]bool{62: true}}
		tool := &enteringAckTool{fakeTool: fakeTool{name: "zcode", multi: true}, ackOnInput: true}
		mach := fakeMachine{parents: map[int]int{999: 4242}}
		l := NewDeliverer(c.call, []contract.Tool{tool}, mach)
		l.File = stateFile

		for _, sid := range []int64{61, 62} {
			key := "sess_61"
			if sid == 62 {
				key = "sess_62"
			}
			if _, err := l.serve(contract.Signal{Tool: "zcode", SessionID: sid, WithSessionID: true, Key: key, PID: 4242, WithPID: true}, 999, true, false); err != nil {
				t.Fatalf("serve %d: %v", sid, err)
			}
		}
		l.Deposit(l.ServedOf(61), []any{item(10, 35, "S")})
		l.Deposit(l.ServedOf(62), []any{item(20, 35, "S")})
		tool.created[0].entered = []string{"10"}
		tool.created[1].entered = []string{"20"}
		l.CollectEntries()
		l.SendAcks()

		if s1 := l.ServedOf(61); s1.toAck != "" || len(s1.acking) != 0 {
			t.Fatalf("session 61 should be cleared: %+v", s1)
		}
		if s2 := l.ServedOf(62); s2.toAck != "20.0" || !s2.acking["20"] {
			t.Fatalf("omitted session 62 should keep pending ack: %+v", s2)
		}
		sessions := stateSessions(t, stateFile)
		if _, ok := sessions[0]["to_ack"]; ok {
			t.Fatalf("session 61 to_ack should be cleared on disk: %#v", sessions[0])
		}
		if sessions[1]["to_ack"] != "20.0" || !reflect.DeepEqual(sessions[1]["acking"], []any{"20"}) {
			t.Fatalf("session 62 to_ack should remain on disk: %#v", sessions[1])
		}
	})

	t.Run("concurrent CollectEntries while SendAcks is in flight", func(t *testing.T) {
		stateFile := filepath.Join(t.TempDir(), "livraisons.json")
		c := &persistFakeCall{ackTaken: true}
		tool := &enteringAckTool{fakeTool: fakeTool{name: "claude-code"}, ackOnInput: true}
		mach := fakeMachine{parents: map[int]int{999: 4242}}
		l := NewDeliverer(c.call, []contract.Tool{tool}, mach)
		l.File = stateFile

		if _, err := l.serve(contract.Signal{Tool: "claude-code", SessionID: 61, WithSessionID: true, Key: "k1", PID: 4242, WithPID: true}, 999, true, false); err != nil {
			t.Fatalf("serve: %v", err)
		}
		s := l.ServedOf(61)
		l.Deposit(s, []any{item(10, 35, "S"), item(12, 35, "S")})
		tool.created[0].entered = []string{"10"}
		l.CollectEntries()

		c.onAckInFlight = func() {
			c.onAckInFlight = nil
			tool.created[0].entered = []string{"12"}
			l.CollectEntries()
		}
		l.SendAcks()

		if s.toAck != "12.0" || s.acking["10"] || !s.acking["12"] {
			t.Fatalf("newer receipt lost or old kept: toAck=%q acking=%v", s.toAck, s.acking)
		}
		sessions := stateSessions(t, stateFile)
		if sessions[0]["to_ack"] != "12.0" || !reflect.DeepEqual(sessions[0]["acking"], []any{"12"}) {
			t.Fatalf("disk state mismatch after concurrent CollectEntries: %#v", sessions[0])
		}
	})
}
