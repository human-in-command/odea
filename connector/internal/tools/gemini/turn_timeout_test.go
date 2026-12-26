package gemini

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"odea/connector/internal/contract"
)

// stubACPEngine: an acpEngine whose only live behavior is LastProgress.
type stubACPEngine struct {
	progress time.Time
}

func (s *stubACPEngine) Call(context.Context, string, any) (json.RawMessage, error) {
	return nil, nil
}

func (s *stubACPEngine) Notify(string, any) error { return nil }

func (s *stubACPEngine) Prompt(int64, string, string, func()) (<-chan acpPromptResponse, error) {
	return nil, nil
}

func (s *stubACPEngine) WatchAdoptedPrompt(int64, func()) <-chan acpPromptResponse { return nil }

func (s *stubACPEngine) LastContext() (int64, string) {
	if s.progress.IsZero() {
		return 0, ""
	}
	return 1, s.progress.UTC().Format("2006-01-02T15:04:05.000000Z")
}

func (s *stubACPEngine) LastError() string { return "" }

func (s *stubACPEngine) LastProgress() time.Time { return s.progress }

func (s *stubACPEngine) Alive() bool { return true }

func (s *stubACPEngine) Detached() bool { return false }

func (s *stubACPEngine) Close() {}

func TestIsACPTurnStalled(t *testing.T) {
	now := time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)
	turnSince := now.Add(-40 * time.Minute)
	timeout := 30 * time.Minute

	cases := map[string]struct {
		turnSince, lastProgress, transcriptMod time.Time
		transcriptAdvanced                     bool
		want                                   bool
	}{
		"below threshold":       {turnSince: now.Add(-20 * time.Minute), want: false},
		"above threshold":       {turnSince: turnSince, want: true},
		"recent acp progress":   {turnSince: turnSince, lastProgress: now.Add(-5 * time.Minute), want: false},
		"stale acp progress":    {turnSince: turnSince, lastProgress: now.Add(-35 * time.Minute), want: true},
		"recent transcript":     {turnSince: turnSince, transcriptMod: now.Add(-5 * time.Minute), transcriptAdvanced: true, want: false},
		"stale transcript":      {turnSince: turnSince, transcriptMod: now.Add(-35 * time.Minute), transcriptAdvanced: true, want: true},
		"stale transcript kept": {turnSince: turnSince, transcriptMod: now.Add(-35 * time.Minute), transcriptAdvanced: false, want: true},
		"no signal at all":      {want: false},
	}
	for name, tc := range cases {
		if got := isACPTurnStalled(now, tc.turnSince, tc.lastProgress, tc.transcriptMod, tc.transcriptAdvanced, timeout); got != tc.want {
			t.Errorf("%s: isACPTurnStalled = %v, want %v", name, got, tc.want)
		}
	}
	if isACPTurnStalled(now, turnSince, time.Time{}, time.Time{}, false, 0) {
		t.Error("disabled timeout must never stall")
	}
}

// timeoutAgent: a trial agent on a fake clock with one in-ACP-turn conversation
// whose turn started at turnSince and whose engine last progressed at progress.
func timeoutAgent(t *testing.T, now, turnSince, progress time.Time) (*Agent, *conversation) {
	t.Helper()
	a := trialAgent(t)
	a.clock = func() time.Time { return now }
	c := &conversation{
		Key:           "zomb",
		Conversation:  "conv-zomb",
		Code:          "zomb1",
		inACPTurn:     true,
		promptIDACP:   7,
		acpStepBefore: -1,
		TurnSince:     turnSince.UTC().Format(time.RFC3339Nano),
		acp:           &stubACPEngine{progress: progress},
	}
	a.mu.Lock()
	a.convs["zomb"] = c
	a.mu.Unlock()
	return a, c
}

func TestExpireStalledACPTurnZombieAndHealthy(t *testing.T) {
	now := time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)

	// Healthy long turn: ACP progress 5 minutes ago keeps it busy.
	a, c := timeoutAgent(t, now, now.Add(-40*time.Minute), now.Add(-5*time.Minute))
	if !a.busyForDelivery(c) {
		t.Fatal("healthy long turn must stay busy")
	}
	if !c.inACPTurn || c.stalledPromptID != 0 {
		t.Fatal("healthy long turn must keep its in-flight turn state")
	}

	// Zombie turn: 35 minutes of silence on every signal.
	az, cz := timeoutAgent(t, now, now.Add(-35*time.Minute), time.Time{})
	if az.busyForDelivery(cz) {
		t.Fatal("zombie turn must not stay busy")
	}
	if cz.inACPTurn {
		t.Fatal("zombie turn must clear inACPTurn")
	}
	if cz.TurnEnd == "" {
		t.Fatal("zombie turn must record TurnEnd")
	}
	if cz.stalledPromptID != 7 {
		t.Fatal("zombie turn must mark its prompt as the stalled one")
	}

	// ReadActivity now reports idle, and a second pass changes nothing.
	act, _, err := az.ReadActivity(&contract.LocalSession{Key: "zomb"})
	if err != nil || act.State != contract.ActivityIdle {
		t.Fatalf("expired turn activity = %+v err=%v, want idle", act, err)
	}
	if az.busyForDelivery(cz) || cz.inACPTurn || cz.stalledPromptID != 7 {
		t.Fatal("second pass must leave the expired turn idle and unreported")
	}
}

func TestExpireStalledACPTurnRespectsTranscriptAndOverride(t *testing.T) {
	now := time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)

	// A transcript that advanced 5 minutes ago is progress: the turn survives.
	a, c := timeoutAgent(t, now, now.Add(-40*time.Minute), time.Time{})
	c.acpStepBefore = 2
	path := a.transcriptPath(c.Conversation)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	line := `{"step_index": 5, "type": "PLANNER_RESPONSE", "tool_calls": [{"id": "t1"}], "created_at": "` +
		now.UTC().Format(time.RFC3339Nano) + `"}` + "\n"
	if err := os.WriteFile(path, []byte(line), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, now.Add(-5*time.Minute), now.Add(-5*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if !a.busyForDelivery(c) {
		t.Fatal("turn with recent transcript advance must stay busy")
	}
	if c.stalledPromptID != 0 {
		t.Fatal("turn with recent transcript advance must not be expired")
	}

	// An explicit shorter override expires the same 20-minute-old silence.
	ao, co := timeoutAgent(t, now, now.Add(-20*time.Minute), time.Time{})
	ao.acpTurnIdleTimeout = 15 * time.Minute
	if ao.busyForDelivery(co) {
		t.Fatal("20m-old silent turn must expire under a 15m override")
	}
	if co.inACPTurn {
		t.Fatal("overridden expiry must clear inACPTurn")
	}

	// A first turn not finished yet (awaitsFirst) is never expired.
	af, cf := timeoutAgent(t, now, now.Add(-40*time.Minute), time.Time{})
	cf.awaitsFirst = true
	if !af.busyForDelivery(cf) {
		t.Fatal("awaitsFirst conversation must stay busy")
	}
	if !cf.inACPTurn {
		t.Fatal("awaitsFirst conversation must keep inACPTurn")
	}
}

// goneACPEngine: an acpEngine whose Prompt fails the way a withdrawn model
// does — synchronously (promptErr) or on the response channel (respErr).
type goneACPEngine struct {
	promptErr error
	respErr   error
}

func (s *goneACPEngine) Call(context.Context, string, any) (json.RawMessage, error) {
	return nil, nil
}

func (s *goneACPEngine) Notify(string, any) error { return nil }

func (s *goneACPEngine) Prompt(int64, string, string, func()) (<-chan acpPromptResponse, error) {
	if s.promptErr != nil {
		return nil, s.promptErr
	}
	ch := make(chan acpPromptResponse, 1)
	ch <- acpPromptResponse{Err: s.respErr}
	return ch, nil
}

func (s *goneACPEngine) WatchAdoptedPrompt(int64, func()) <-chan acpPromptResponse { return nil }
func (s *goneACPEngine) LastContext() (int64, string)                              { return 0, "" }
func (s *goneACPEngine) LastError() string                                         { return "" }
func (s *goneACPEngine) LastProgress() time.Time                                   { return time.Time{} }
func (s *goneACPEngine) Alive() bool                                               { return true }
func (s *goneACPEngine) Detached() bool                                            { return false }
func (s *goneACPEngine) Close()                                                    {}

// TestACPTurnWithdrawnModelGivesUp: the real 404 sentence through the ACP
// resume path — the prompt send failing, and the failure arriving later in
// the background. Both give up at once and drop the batch (one attempt, no
// second one).
func TestACPTurnWithdrawnModelGivesUp(t *testing.T) {
	gone := "Not Found: The requested model demo/some-1.1:free does not exist (HTTP 404)"
	batch := []entry{{id: "m1", text: "ping"}}

	setup := func(engine acpEngine) (*Agent, *conversation, *agentDelivery, func() []contract.TurnResult) {
		a := trialAgent(t)
		var mu sync.Mutex
		var events []contract.TurnResult
		a.OnTurn(func(r contract.TurnResult) {
			mu.Lock()
			events = append(events, r)
			mu.Unlock()
		})
		c := &conversation{
			Key: "kgone", Job: "kgone", Conversation: "conv-gone0042", Code: "cgone",
			Folder: t.TempDir(), acp: engine,
		}
		a.retain(c)
		return a, c, &agentDelivery{tool: a, key: c.Key}, func() []contract.TurnResult {
			mu.Lock()
			defer mu.Unlock()
			return append([]contract.TurnResult(nil), events...)
		}
	}

	// the prompt send itself fails with the withdrawn-model sentence
	_, c, ld, events := setup(&goneACPEngine{promptErr: errors.New(gone)})
	if r := ld.acpTurn(c, "bin", c.Folder, "", "ping", []string{"m1"}, batch); r != turnAbandon {
		t.Fatalf("prompt-send failure on a withdrawn model: res = %d, want turnAbandon (batch dropped)", r)
	}
	if ev := events(); len(ev) != 1 || !ev[0].GaveUp || ev[0].First || ev[0].Key != "kgone" {
		t.Fatalf("events = %+v, want one gave-up non-first event for kgone", ev)
	}

	// the failure arrives in the background (resp.Err after the prompt went out)
	a2, c2, ld2, events2 := setup(&goneACPEngine{respErr: errors.New(gone)})
	if r := ld2.acpTurn(c2, "bin", c2.Folder, "", "ping", []string{"m1"}, batch); r != turnInFlight {
		t.Fatalf("background failure setup: res = %d, want turnInFlight", r)
	}
	a2.jobs.Wait()
	if ev := events2(); len(ev) != 1 || !ev[0].GaveUp || ev[0].First {
		t.Fatalf("background events = %+v, want one gave-up non-first event", ev)
	}
	ld2.mu.Lock()
	requeued, inFlight := len(ld2.file), len(ld2.inFlight)
	ld2.mu.Unlock()
	if requeued != 0 || inFlight != 0 {
		t.Fatalf("the batch must be dropped, not requeued: file=%d inFlight=%d", requeued, inFlight)
	}
}

func TestACPClientLastProgressAllUpdates(t *testing.T) {
	now := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)
	updates := []string{
		"agent_message_chunk",
		"agent_thought_chunk",
		"tool_call",
		"tool_call_update",
		"usage_update",
		"user_message_chunk",
	}
	for i, kind := range updates {
		stamp := now.Add(time.Duration(i+1) * time.Minute)
		cli := &acpClient{
			clock:   func() time.Time { return stamp },
			prompts: map[int64]*acpPromptWait{1: {}},
		}
		payload := `{"update":{"sessionUpdate":"` + kind + `"}}`
		cli.handleUpdate([]byte(payload))
		if got := cli.LastProgress(); !got.Equal(stamp) {
			t.Fatalf("%s: LastProgress = %v, want %v", kind, got, stamp)
		}
	}

	a, c := timeoutAgent(t, now.Add(50*time.Minute), now, time.Time{})
	c.acp = &acpClient{
		lastProgress: now.Add(45 * time.Minute),
	}
	if !a.busyForDelivery(c) {
		t.Fatal("recent LastProgress (e.g. tool_call_update) must prevent timeout")
	}
}

func TestExpireStalledACPTurnBlockedByRunCommandChild(t *testing.T) {
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	a, c := timeoutAgent(t, now, now.Add(-45*time.Minute), time.Time{})
	hasChild := true
	a.hasBackgroundChild = func(int, string, bool) bool { return hasChild }

	if !a.busyForDelivery(c) {
		t.Fatal("live run_command child under enginePID must prevent timeout")
	}
	if !c.inACPTurn || c.stalledPromptID != 0 {
		t.Fatal("turn with live child must keep its in-flight state")
	}

	hasChild = false
	if a.busyForDelivery(c) {
		t.Fatal("once run_command child exits, silent turn must expire")
	}
	if c.inACPTurn || c.stalledPromptID != 7 {
		t.Fatalf("expired turn state not cleaned: inACPTurn=%v stalledPromptID=%d", c.inACPTurn, c.stalledPromptID)
	}
}

func TestExpireStalledACPTurnClosesEngineAndRequeuesUnentered(t *testing.T) {
	backupFailure := failureWait
	failureWait = time.Hour
	t.Cleanup(func() { failureWait = backupFailure })

	var muClock sync.Mutex
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	a := trialAgent(t)
	a.clock = func() time.Time {
		muClock.Lock()
		defer muClock.Unlock()
		return now
	}
	a.acpTurnIdleTimeout = 10 * time.Minute

	repo := filepath.Join(a.home, "repo")
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	binAgy := filepath.Join(a.home, "agy")
	if err := os.WriteFile(binAgy, []byte("bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	a.candidates = func() []string { return []string{binAgy} }
	a.gitRoot = func(string) string { return repo }
	a.workRoot = func(string) string { return repo }
	a.trust = func(string) bool { return true }
	a.checked = func(string) bool { return true }

	const convID = "deadbeef-1111-2222-3333-444444444444"
	c2sR, c2sW := io.Pipe()
	s2cR, s2cW := io.Pipe()
	promptSent := make(chan struct{})
	go func() {
		r := bufio.NewReader(c2sR)
		if _, err := r.ReadBytes('\n'); err == nil {
			close(promptSent)
		}
		_, _ = io.Copy(io.Discard, r)
	}()

	eng := newACPClientFromStream(bufio.NewReader(s2cR), c2sW, acpConfig{
		Key:   "k-stall",
		Clock: a.clock,
	}, true, "", func() {
		_ = s2cW.Close()
		_ = c2sR.Close()
	}, true)

	c := &conversation{
		Key:          "k-stall",
		Job:          "k-stall",
		Conversation: convID,
		Folder:       repo,
		Code:         "cstll",
		acp:          eng,
		ACPRelay: &persistedACPRelay{
			Socket:       filepath.Join(a.home, "k-stall.sock"),
			ACPSession:   convID,
			InFlightTurn: true,
		},
	}
	a.retain(c)
	l := &agentDelivery{tool: a, key: c.Key}
	a.deliveries.Keep(c.Key, l)
	defer l.Close()

	batch := []entry{{id: "m-unentered", text: "wake up"}}
	if res := l.acpTurn(c, binAgy, repo, "", "wake up", []string{"m-unentered"}, batch); res != turnInFlight {
		t.Fatalf("acpTurn = %d, want turnInFlight", res)
	}
	<-promptSent
	muClock.Lock()
	now = now.Add(20 * time.Minute)
	muClock.Unlock()

	if a.busyForDelivery(c) {
		t.Fatal("stalled turn must expire and clear busy state")
	}
	a.jobs.Wait()

	a.mu.Lock()
	inTurn := c.inACPTurn
	promptID := c.promptIDACP
	stepBefore := c.acpStepBefore
	msgs := len(c.acpMessages)
	acpEng := c.acp
	rel := c.ACPRelay
	a.mu.Unlock()
	if inTurn || promptID != 0 || stepBefore != -1 || msgs != 0 || acpEng != nil || rel != nil {
		t.Fatalf("stalled turn cleanup incomplete: inTurn=%v promptID=%d stepBefore=%d msgs=%d acp=%v rel=%v",
			inTurn, promptID, stepBefore, msgs, acpEng != nil, rel != nil)
	}
	if eng.Alive() {
		t.Fatal("stalled ACP engine must be closed on timeout")
	}
	l.mu.Lock()
	requeued := len(l.file)
	inFlight := len(l.inFlight)
	l.mu.Unlock()
	if requeued != 1 || inFlight != 0 || l.file[0].id != "m-unentered" {
		t.Fatalf("expected unentered batch requeued with zero inFlight, got file=%+v inFlight=%d", l.file, inFlight)
	}
	raw, err := os.ReadFile(a.fileState)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), `"turn_in_flight":true`) {
		t.Fatalf("persisted state kept stale turn_in_flight: %s", raw)
	}
}

type deadACPEngine struct {
	goneACPEngine
}

func (deadACPEngine) Alive() bool { return false }

func TestStalledACPTurnFailedWithNewLiveRelayRequeuesMessage(t *testing.T) {
	backupFailure := failureWait
	failureWait = time.Hour
	t.Cleanup(func() { failureWait = backupFailure })

	a := trialAgent(t)
	a.machine = &trialRelayMachine{starts: map[int]string{5001: "s1", 5002: "s2"}}

	m1 := &deadACPEngine{}
	m2 := &stubACPEngine{}
	rel2 := &persistedACPRelay{
		PID:          5001,
		Start:        "s1",
		EnginePID:    5002,
		EngineStart:  "s2",
		PromptID:     102,
		InFlightTurn: true,
	}
	c := &conversation{
		Key:             "k-stalled-evict",
		Job:             "k-stalled-evict",
		Conversation:    "conv-stalled-evict",
		Folder:          "/repo",
		Code:            "ste1",
		acp:             m2,
		inACPTurn:       true,
		promptIDACP:     102,
		lastACPPromptID: 102,
		stalledPromptID: 101,
		ACPRelay:        rel2,
	}
	a.retain(c)
	l := &agentDelivery{tool: a, key: c.Key}
	defer l.Close()

	batch := []entry{{id: "m1", text: "hello"}}
	l.mu.Lock()
	l.addInFlightLocked(batch)
	l.mu.Unlock()

	run := &acpTurnRun{
		l:          l,
		c:          c,
		m:          m1,
		promptID:   101,
		stepBefore: -1,
		sessionID:  c.Conversation,
		ids:        []string{"m1"},
		batch:      batch,
	}
	run.failed(errors.New("closed"), true)

	if run.evicted {
		t.Fatal("stalled prompt with newer live relay must not be treated as evicted")
	}
	l.mu.Lock()
	requeued := append([]entry(nil), l.file...)
	inFlight := len(l.inFlight)
	l.mu.Unlock()
	if len(requeued) != 1 || requeued[0].id != "m1" || inFlight != 0 {
		t.Fatalf("expected m1 requeued and inFlight cleared, got file=%+v inFlight=%d", requeued, inFlight)
	}
	a.mu.Lock()
	keptEngine := c.acp == m2
	keptRelay := c.ACPRelay == rel2
	a.mu.Unlock()
	if !keptEngine || !keptRelay {
		t.Fatalf("newer live engine/relay must remain intact: keptEngine=%v keptRelay=%v", keptEngine, keptRelay)
	}
}

func TestReadActivityChecksTranscriptWhenInTurnWithoutLiveACP(t *testing.T) {
	now := time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)
	a, c := timeoutAgent(t, now, now.Add(-40*time.Minute), time.Time{})
	c.acp = nil
	c.acpStepBefore = 2

	path := a.transcriptPath(c.Conversation)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	line := `{"step_index": 5, "type": "PLANNER_RESPONSE", "tool_calls": [{"id": "t1"}], "created_at": "` +
		now.UTC().Format(time.RFC3339Nano) + `"}` + "\n"
	if err := os.WriteFile(path, []byte(line), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, now.Add(-5*time.Minute), now.Add(-5*time.Minute)); err != nil {
		t.Fatal(err)
	}

	act, ok, err := a.ReadActivity(&contract.LocalSession{Key: c.Key})
	if err != nil || !ok || act.State != contract.ActivityWorking {
		t.Fatalf("ReadActivity = %+v ok=%v err=%v, want working", act, ok, err)
	}
	if c.stalledPromptID != 0 {
		t.Fatalf("turn with recent transcript advance must not be expired, stalledPromptID=%d", c.stalledPromptID)
	}
}
