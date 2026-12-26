package gemini

import (
	"bufio"
	"bytes"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"odea/connector/internal/contract"
)

func TestACPEnginePathsUseUniquePerInstanceNonce(t *testing.T) {
	a := trialAgent(t)
	s1, e1, j1, err := a.acpEnginePaths("gemini-1-1")
	if err != nil {
		t.Fatal(err)
	}
	s2, e2, j2, err := a.acpEnginePaths("gemini-1-1")
	if err != nil {
		t.Fatal(err)
	}
	if s1 == s2 || e1 == e2 || j1 == j2 {
		t.Fatalf("expected distinct per-instance paths: (%q,%q,%q) vs (%q,%q,%q)", s1, e1, j1, s2, e2, j2)
	}
	if err := os.WriteFile(s2, []byte("live"), 0o600); err != nil {
		t.Fatal(err)
	}
	_ = os.Remove(s1)
	if _, err := os.Stat(s2); err != nil {
		t.Fatalf("removing old relay socket touched new socket: %v", err)
	}
}

func TestPostInvocationDoesNotAckNewSteeredPromptBeforeFirstStep(t *testing.T) {
	a := trialAgent(t)
	const (
		job    = "gemini-1795002549-pi"
		convID = "25490000-1111-2222-3333-444444444401"
	)
	path := a.transcriptPath(convID)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(`{"step_index":4,"type":"PLANNER_RESPONSE","tool_calls":[]}`+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	c := &conversation{
		Key:            job,
		Job:            job,
		Conversation:   convID,
		SID:            25491,
		Code:           "pi49",
		acp:            &stubACPEngine{},
		inACPTurn:      true,
		promptIDACP:    200,
		acpStepBefore:  4,
		turnStepBefore: 4,
		acpMessages:    []string{"m-new"},
	}
	a.retain(c)
	loc, no := a.LocalSession(contract.SessionRef{SessionKey: job, SessionID: &c.SID})
	if no != nil {
		t.Fatal(no)
	}
	liv, err := a.OpenDelivery(loc, contract.Signal{Tool: Tool, Key: job, SessionID: c.SID, WithSessionID: true})
	if err != nil {
		t.Fatal(err)
	}
	defer liv.Close()
	if err := liv.Deliver("queued", &contract.DeliveryMessage{ID: "m-queued", Thread: "10"}); err != nil {
		t.Fatal(err)
	}
	a.jobs.Wait()

	svc := &fakeShimService{agent: a}
	var out, errB bytes.Buffer
	a.Run("apres-invocation", []byte(`{"conversationId":"`+convID+`"}`), []string{"ODEA_GEMINI_JOB=" + job}, svc, &out, &errB)
	if strings.TrimSpace(out.String()) != "{}" {
		t.Fatalf("stale PostInvocation injected into replaced prompt: %q", out.String())
	}
	if ent := liv.(contract.Entered).Entered(); len(ent) != 0 {
		t.Fatalf("stale PostInvocation prematurely acked new prompt messages: %v", ent)
	}
	out.Reset()
	a.Run("before-invocation", []byte(`{"conversationId":"`+convID+`","invocationNum":1}`), []string{"ODEA_GEMINI_JOB=" + job}, svc, &out, &errB)
	if strings.TrimSpace(out.String()) != "{}" {
		t.Fatalf("stale PreInvocation injected into replaced prompt: %q", out.String())
	}
	if ent := liv.(contract.Entered).Entered(); len(ent) != 0 {
		t.Fatalf("stale PreInvocation prematurely acked new prompt messages: %v", ent)
	}

	// Once P2 writes step 5, PostInvocation acknowledges m-new and injects m-queued.
	if err := os.WriteFile(path, []byte(
		`{"step_index":4,"type":"PLANNER_RESPONSE","tool_calls":[]}`+"\n"+
			`{"step_index":5,"type":"PLANNER_RESPONSE","tool_calls":[{"name":"run_command"}]}`+"\n",
	), 0o600); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	a.Run("apres-invocation", []byte(`{"conversationId":"`+convID+`"}`), []string{"ODEA_GEMINI_JOB=" + job}, svc, &out, &errB)
	if !strings.Contains(out.String(), "queued") {
		t.Fatalf("expected queued message injected once P2 advanced transcript: %q", out.String())
	}
	ent := liv.(contract.Entered).Entered()
	if !slices.Contains(ent, "m-new") || !slices.Contains(ent, "m-queued") {
		t.Fatalf("expected m-new and m-queued entered, got %v", ent)
	}
}

func TestBusyForDeliveryStaysTrueDuringPostInvocation(t *testing.T) {
	a := trialAgent(t)
	const convID = "25490000-1111-2222-3333-444444444402"
	path := a.transcriptPath(convID)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(`{"step_index":4,"type":"PLANNER_RESPONSE","tool_calls":[]}`+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	c := &conversation{
		Key:           "k-postinv",
		Conversation:  convID,
		acp:           &stubACPEngine{},
		inACPTurn:     true,
		promptIDACP:   10,
		acpStepBefore: 1,
	}
	a.beginPostInvocation(c)
	if !a.busyForDelivery(c) {
		t.Fatal("busyForDelivery must stay true while PostInvocation is executing")
	}
	a.endPostInvocation(c)
	if a.busyForDelivery(c) {
		t.Fatal("busyForDelivery must become false once PostInvocation finishes at PLANNER_RESPONSE")
	}
}

func TestSteeredTurnKeepsOriginalTurnDurationInJournal(t *testing.T) {
	var muClock sync.Mutex
	now := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	a := trialAgent(t)
	a.clock = func() time.Time {
		muClock.Lock()
		defer muClock.Unlock()
		return now
	}
	var muLog sync.Mutex
	var logs []string
	a.Journal = func(s string) {
		muLog.Lock()
		logs = append(logs, s)
		muLog.Unlock()
	}

	c := &conversation{Key: "k-dur", Job: "k-dur", Conversation: "conv-dur", Folder: "/repo"}
	a.retain(c)
	l := &agentDelivery{tool: a, key: c.Key}

	p1Since := a.beginACPTurn(c, 100, false, []string{"m1"}, 1)
	ch1 := make(chan acpPromptResponse, 1)
	run1 := &acpTurnRun{
		l:         l,
		c:         c,
		m:         &stubACPEngine{},
		promptID:  100,
		sessionID: c.Conversation,
		since:     p1Since,
		ids:       []string{"m1"},
		batch:     []entry{{id: "m1", text: "first"}},
	}

	// 90 seconds later, steering prompt P2 begins and overwrites c.TurnSince.
	muClock.Lock()
	now = now.Add(90 * time.Second)
	muClock.Unlock()
	p2Since := a.beginACPTurn(c, 200, false, []string{"m2"}, 4)
	if p2Since == p1Since {
		t.Fatal("expected P2 to record a newer TurnSince")
	}

	// P1 yields at T0+90s and settles: its completion log must say 1m30s, never 0s.
	ch1 <- acpPromptResponse{StopReason: "end_turn", Text: "Done."}
	run1.settle(ch1)

	muLog.Lock()
	joined := strings.Join(logs, "\n")
	muLog.Unlock()
	if !strings.Contains(joined, "in 1m30s") || strings.Contains(joined, "in 0s") {
		t.Fatalf("steered turn logged wrong duration: %s", joined)
	}
}

func TestStartRealACPLogsRelayFailureBeforeDirectFallback(t *testing.T) {
	a := trialAgent(t)
	var logs []string
	a.Journal = func(s string) { logs = append(logs, s) }
	a.offService = nil

	_, _, err := a.startRealACP(acpConfig{
		Key:    "k-fallback",
		Binary: filepath.Join(a.home, "nonexistent-agy"),
		Folder: a.home,
	})
	if err == nil {
		t.Fatal("expected direct ACP error for nonexistent binary")
	}
	joined := strings.Join(logs, "\n")
	if !strings.Contains(joined, "acp relay failed") || !strings.Contains(joined, "falling back to direct pipes") {
		t.Fatalf("missing relay failure fallback log: %s", joined)
	}
}

func TestCleanOrphanEngineFilesPreservesActiveAndStarting(t *testing.T) {
	a := trialAgent(t)
	dir := a.acpEnginesFolder()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}

	activeSock := filepath.Join(dir, "active-1.sock")
	activeErr := filepath.Join(dir, "active-1.err")
	activeLog := filepath.Join(dir, "active-1.relais.log")
	pendingErr := filepath.Join(dir, "starting-2.err")
	orphanSock := filepath.Join(dir, "orphan-3.sock")
	orphanErr := filepath.Join(dir, "orphan-3.err")
	orphanLog := filepath.Join(dir, "orphan-3.relais.log")
	keepOther := filepath.Join(dir, "notes.txt")

	for _, p := range []string{activeSock, activeErr, activeLog, pendingErr, orphanSock, orphanErr, orphanLog, keepOther} {
		if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	a.retain(&conversation{
		Key:      "k-live",
		Job:      "k-live",
		ACPRelay: &persistedACPRelay{Socket: activeSock, Errors: activeErr},
	})
	a.trackPendingRelayFiles([]string{pendingErr}, true)

	a.cleanOrphanEngineFiles()

	for _, p := range []string{activeSock, activeErr, activeLog, pendingErr, keepOther} {
		if _, err := os.Stat(p); err != nil {
			t.Errorf("file %s should have been preserved: %v", p, err)
		}
	}
	for _, p := range []string{orphanSock, orphanErr, orphanLog} {
		if _, err := os.Stat(p); !os.IsNotExist(err) {
			t.Errorf("orphan file %s should have been removed", p)
		}
	}
}

func TestACPSessionCancelAndCloseOnTimeoutAndTerminate(t *testing.T) {
	a := trialAgent(t)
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
	a.declare = func(contract.Signal) (contract.Declared, error) {
		return contract.Declared{SessionID: 9991, Code: "cls9"}, nil
	}

	const convID = "25490000-1111-2222-3333-444444444499"
	srv := &memoryACPServer{createdSession: convID}
	a.buildACP = srv.plug

	sl, err := a.Launch(contract.Launch{Folder: repo, Role: "W", Instruction: "hi"})
	if err != nil {
		t.Fatal(err)
	}
	a.jobs.Wait()

	if _, err := a.Terminate(contract.TerminateTarget{Job: sl.Job}); err != nil {
		t.Fatal(err)
	}
	srv.mu.Lock()
	closed := append([]string(nil), srv.closedSessions...)
	srv.mu.Unlock()
	if !slices.Equal(closed, []string{convID}) {
		t.Fatalf("expected session/close for %s on Terminate, got %v", convID, closed)
	}

	// Timeout case: expireStalledACPTurnWith emits session/cancel notification before Close.
	now := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	a2 := trialAgent(t)
	a2.clock = func() time.Time { return now }
	a2.acpTurnIdleTimeout = 5 * time.Minute

	c2sR, c2sW := io.Pipe()
	s2cR, s2cW := io.Pipe()
	var muLines sync.Mutex
	var seenLines []string
	doneRead := make(chan struct{})
	go func() {
		defer close(doneRead)
		r := bufio.NewReader(c2sR)
		for {
			line, err := r.ReadBytes('\n')
			if len(line) > 0 {
				muLines.Lock()
				seenLines = append(seenLines, string(line))
				muLines.Unlock()
			}
			if err != nil {
				return
			}
		}
	}()
	eng := newACPClientFromStream(bufio.NewReader(s2cR), c2sW, acpConfig{Key: "k-cancel", Clock: a2.clock},
		true, "", func() { _ = s2cW.Close(); _ = c2sR.Close() }, true)
	c2 := &conversation{
		Key:          "k-cancel",
		Conversation: convID,
		Code:         "can1",
		inACPTurn:    true,
		promptIDACP:  77,
		TurnSince:    now.Add(-15 * time.Minute).UTC().Format(time.RFC3339Nano),
		acp:          eng,
	}
	a2.retain(c2)
	if a2.busyForDelivery(c2) {
		t.Fatal("stalled turn should expire")
	}
	<-doneRead
	muLines.Lock()
	all := strings.Join(seenLines, "\n")
	muLines.Unlock()
	if !strings.Contains(all, `"method":"session/cancel"`) || !strings.Contains(all, convID) {
		t.Fatalf("expected session/cancel notification before Close, got %s", all)
	}
}

func TestCutACPRelayStopsEngineBeforeRelay(t *testing.T) {
	a := trialAgent(t)
	m := &trialRelayMachine{starts: map[int]string{101: "s-relay", 202: "s-engine"}}
	a.machine = m
	sock, errs, rlog, err := a.acpEnginePaths("k-cut")
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{sock, errs, rlog} {
		if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	a.trackPendingRelayFiles([]string{sock, errs, rlog}, true)

	var order []string
	var relayAliveAtStop bool
	a.cutACPRelayWith(&persistedACPRelay{
		Socket:      sock,
		Errors:      errs,
		PID:         101,
		Start:       "s-relay",
		EnginePID:   202,
		EngineStart: "s-engine",
	}, func(pid int) error {
		order = append(order, "engine")
		if pid != 202 {
			t.Fatalf("unexpected engine pid %d", pid)
		}
		return nil
	}, func(pid int, alive func() bool) {
		order = append(order, "relay")
		if pid != 101 {
			t.Fatalf("unexpected relay pid %d", pid)
		}
		relayAliveAtStop = alive()
		m.mu.Lock()
		delete(m.starts, 101)
		m.mu.Unlock()
		if alive() {
			t.Fatal("expected alive() to return false after relay exit")
		}
	})

	if !slices.Equal(order, []string{"engine", "relay"}) {
		t.Fatalf("expected engine stopped before relay, got %v", order)
	}
	if !relayAliveAtStop {
		t.Fatal("expected alive() true before relay exit")
	}
	for _, p := range []string{sock, errs, rlog} {
		if _, err := os.Stat(p); !os.IsNotExist(err) {
			t.Errorf("expected relay file %s removed", p)
		}
	}
	a.mu.Lock()
	pending := len(a.pendingRelayFiles)
	a.mu.Unlock()
	if pending != 0 {
		t.Fatalf("expected pendingRelayFiles untracked, got %d", pending)
	}

	// Dead engine is skipped while live relay is still stopped.
	order = nil
	m.mu.Lock()
	m.starts = map[int]string{303: "s-relay-2"}
	m.mu.Unlock()
	a.cutACPRelayWith(&persistedACPRelay{
		PID:         303,
		Start:       "s-relay-2",
		EnginePID:   404,
		EngineStart: "s-dead",
	}, func(int) error {
		order = append(order, "engine")
		return nil
	}, func(int, func() bool) {
		order = append(order, "relay")
	})
	if !slices.Equal(order, []string{"relay"}) {
		t.Fatalf("expected only live relay stopped when engine already dead, got %v", order)
	}
}
