package codex

import (
	"bytes"
	"errors"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"odea/connector/internal/config"
	"odea/connector/internal/contract"
	"odea/connector/internal/machine"
	"odea/shared/apiv3"
)

type movedClock struct{ at, real time.Time }

func newMovedClock() *movedClock {
	now := time.Now()
	return &movedClock{at: now, real: now}
}

func (k *movedClock) Now() time.Time { return k.at.Add(time.Since(k.real)) }

func (k *movedClock) Skip(d time.Duration) { k.at = k.at.Add(d) }

// The daemon's socket, as a plain file: the client only checks that it is there.
func socketFile(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
}

func heldClient(t *testing.T, c *Codex, compose func() (net.Conn, error)) (*Daemon, *heldTimers) {
	t.Helper()
	held := newHeldTimers()
	d := NewDaemon(DaemonSocket(c.home), nil)
	d.timer, d.compose = held.timer, compose
	d.Start()
	c.dmu.Lock()
	c.daemon = d
	c.dmu.Unlock()
	return d, held
}

func joinedComplete(t *testing.T, d *Daemon) {
	t.Helper()
	if ready, complete, reason := d.State(); !ready || !complete {
		t.Fatalf("daemon not joined: ready=%v complete=%v (%s)", ready, complete, reason)
	}
}

func TestLaunchRecordRoundTrip(t *testing.T) {
	c := trialCodex(t, nil)
	if _, ok := readLaunchRecord(c.mailboxes, trialThread); ok {
		t.Fatal("no record expected for a thread that was not spawned")
	}
	want := launchRecord{Role: "builder", Repository: "perso/agora", Action: 8685, Folder: "/tmp/x"}
	if err := writeLaunchRecord(c.mailboxes, trialThread, want); err != nil {
		t.Fatal(err)
	}
	got, ok := readLaunchRecord(c.mailboxes, trialThread)
	if !ok || got != want {
		t.Fatalf("got %+v ok=%v", got, ok)
	}
}

func TestLaunchFollowsProjectApproval(t *testing.T) {
	c := trialCodex(t, nil)
	exe := filepath.Join(t.TempDir(), "codex")
	if err := os.WriteFile(exe, []byte("not run"), 0o600); err != nil {
		t.Fatal(err)
	}
	c.conf = &config.ToolConfig{Binary: exe}
	started := false
	c.startDaemon = func() error { started = true; return errors.New("no daemon in this test") }
	folder := machine.RealPath(t.TempDir())
	launch := func() error {
		_, err := c.Launch(contract.Launch{Folder: folder, Instruction: "x"})
		return err
	}
	var r *contract.Refusal
	for name, checked := range map[string]func(string) bool{
		"no judge": nil,
		"unticked": func(string) bool { return false },
	} {
		c.WireApproval(checked)
		err := launch()
		if !errors.As(err, &r) || !strings.HasPrefix(r.Reason, contract.RefusalRepositoryNotApproved) || started {
			t.Fatalf("%s: err=%v started=%v", name, err, started)
		}
	}
	c.WireApproval(func(repo string) bool { return repo == folder })
	if err := launch(); err == nil || strings.Contains(err.Error(), contract.RefusalRepositoryNotApproved) {
		t.Fatalf("ticked project: %v", err)
	}
}

func TestStartHookCarriesLaunchRecord(t *testing.T) {
	m := &trialMachine{argv: map[int][]string{os.Getppid(): {"/home/u/.local/bin/codex", "app-server"}}}
	c := trialCodex(t, m)
	if err := writeLaunchRecord(c.mailboxes, trialThread, launchRecord{Role: "builder", Repository: "perso/agora", Action: 42}); err != nil {
		t.Fatal(err)
	}
	svc := &trialService{response: contract.NewShimReply(struct{}{})}
	c.Run("demarrer", readFixture(t, "hook-start.json"), nil, svc, &bytes.Buffer{}, &bytes.Buffer{})
	if len(svc.signals) != 1 {
		t.Fatalf("signals: %+v journal: %v", svc.signals, svc.journal)
	}
	s := svc.signals[0]
	if s.Role != "builder" || s.Repository != "perso/agora" || s.Action != 42 || s.Key != trialThread {
		t.Fatalf("signal: %+v", s)
	}

	other := trialCodex(t, m)
	svc2 := &trialService{response: contract.NewShimReply(struct{}{})}
	other.Run("demarrer", readFixture(t, "hook-start.json"), nil, svc2, &bytes.Buffer{}, &bytes.Buffer{})
	if len(svc2.signals) != 1 || svc2.signals[0].Role != "" || svc2.signals[0].Action != 0 {
		t.Fatalf("unspawned thread: %+v", svc2.signals)
	}
}

func TestLaunchRefusals(t *testing.T) {
	c := trialCodex(t, nil)
	exe := filepath.Join(t.TempDir(), "codex")
	if err := os.WriteFile(exe, []byte("not run"), 0o600); err != nil {
		t.Fatal(err)
	}
	c.conf = &config.ToolConfig{Binary: exe}
	for name, l := range map[string]contract.Launch{
		"relative folder": {Folder: "rel", Instruction: "x"},
		"missing folder":  {Folder: "/nonexistent-dir-for-test", Instruction: "x"},
	} {
		_, err := c.Launch(l)
		var r *contract.Refusal
		if err == nil || !errors.As(err, &r) {
			t.Fatalf("%s: want a refusal, got %v", name, err)
		}
	}
	var r *contract.Refusal
	if _, err := c.Terminate(contract.TerminateTarget{SessionKey: "../x"}); !errors.As(err, &r) {
		t.Fatalf("bad key: %v", err)
	}
	if got := c.LaunchCondition(nil); got == "" {
		t.Fatal("no installation must say why launch is unavailable")
	}
	if got := c.LaunchCondition(&contract.Installation{Binary: "/x/codex"}); got != "" {
		t.Fatalf("condition: %q", got)
	}
}

func TestSandboxPolicyKeepsNetwork(t *testing.T) {
	p := sandboxPolicy("/work/repo", "")
	if p.Type != "workspaceWrite" || !p.NetworkAccess {
		t.Fatalf("policy: %+v", p)
	}
	if len(p.WritableRoots) != 1 || p.WritableRoots[0] != "/work/repo" {
		t.Fatalf("roots: %v", p.WritableRoots)
	}
	if sandboxPolicy("/work/repo", "bypassPermissions").Type != "dangerFullAccess" {
		t.Fatal("bypass must drop the sandbox")
	}
}

func TestDaemonEnv(t *testing.T) {
	kept := []string{"PATH=/usr/bin:/bin", "HOME=/home/u", "HTTPS_PROXY=http://proxy.example:3128", "LANG=C.UTF-8"}
	for name, inherited := range map[string][]string{
		"session variables, another CODEX_HOME": {
			"ODEA_SESSION_ID=7", "ODEA_SESSION_CODE=ralab", "ODEA_ROLE=relecteur", "ODEA_REPO=perso/agora",
			"ODEA_OFF=1", ThreadVariable + "=" + trialThread, "CLAUDECODE=1", "CLAUDE_CODE_SESSION_ID=cle-61",
			"CLAUDE_ENV_FILE=/tmp/claude-env", "ZCODE_SESSION_ID=sess_abc", "ZCODE_PROJECT_DIR=/work/x",
			"CODEX_HOME=/home/u/.codex-elsewhere",
		},
		"nothing to discard": nil,
	} {
		want := append(slices.Clone(kept), "CODEX_HOME=/home/u/.codex")
		if got := daemonEnv(append(slices.Clone(kept), inherited...), "/home/u/.codex"); !slices.Equal(got, want) {
			t.Errorf("%s: environment of the daemon:\n got  %v\n want %v", name, got, want)
		}
	}
}

func TestLaunchErrorOnRefusedLogin(t *testing.T) {
	for name, answer := range map[string]string{
		"status and word":      "401 Unauthorized",
		"status with a reason": "request failed with status code 401: token expired",
		"word alone":           "Unauthorized",
		"lower case":           "unauthorized: no credentials",
	} {
		var r *contract.Refusal
		err := launchError(TurnStartMethod, &RPCError{Message: answer + " (detail-of-the-account)"})
		if !errors.As(err, &r) {
			t.Fatalf("%s: want a refusal, got %v", name, err)
		}
		if want := "Codex refused " + TurnStartMethod + ": 401 Unauthorized. "; !strings.HasPrefix(r.Reason, want) {
			t.Errorf("%s: %q", name, r.Reason)
		}
		for _, action := range []string{"`codex login`", "`codex app-server daemon restart`"} {
			if !strings.Contains(r.Reason, action) {
				t.Errorf("%s: %q does not say %s", name, r.Reason, action)
			}
		}
		if strings.Contains(r.Reason, "detail-of-the-account") {
			t.Errorf("%s: the refusal repeats the daemon's text: %q", name, r.Reason)
		}
	}
	for name, answer := range map[string]string{
		"another status":   "400 Bad Request: unknown model",
		"digits in an id":  "thread 0199c1d2-7c30-7a41-9f0e-2f4a6b8c0401 not found",
		"method not found": "unknown variant `agora/sonde-des-methodes`",
	} {
		var r *contract.Refusal
		err := launchError(ThreadStartMethod, &RPCError{Message: answer})
		if want := "Codex refused " + ThreadStartMethod + ": " + answer; !errors.As(err, &r) || r.Reason != want {
			t.Errorf("%s: got %v, want a refusal %q", name, err, want)
		}
	}
	var f *contract.Failure
	if err := launchError(ThreadStartMethod, ErrDaemonMissing); !errors.As(err, &f) {
		t.Errorf("daemon unreachable: want a failure, got %v", err)
	}
}

func TestSpawnRefusedKeepsLoginTextInMachineLog(t *testing.T) {
	c := trialCodex(t, nil)
	var lines []string
	c.journal = func(l string) { lines = append(lines, l) }

	var r *contract.Refusal
	err := c.spawnRefused(TurnStartMethod, &RPCError{Message: "401 Unauthorized: detail-of-the-account"})
	if !errors.As(err, &r) || strings.Contains(r.Reason, "detail-of-the-account") || len(lines) != 1 ||
		!strings.Contains(lines[0], "detail-of-the-account") || !strings.Contains(lines[0], TurnStartMethod) {
		t.Fatalf("refused login — refusal: %v\nmachine log: %q", err, lines)
	}
	err = c.spawnRefused(ThreadStartMethod, &RPCError{Message: "400 Bad Request: detail-of-the-request"})
	if !errors.As(err, &r) || !strings.Contains(r.Reason, "detail-of-the-request") || len(lines) != 1 {
		t.Fatalf("other refusal — refusal: %v\nmachine log: %q", err, lines)
	}
}

func TestReadyDaemonWaitRunsFromDaemonStart(t *testing.T) {
	c := trialCodex(t, nil)
	c.home = t.TempDir()
	k := newMovedClock()
	c.now = k.Now
	c.startDaemon = func() error { k.Skip(time.Hour); return nil }
	polls := 0
	c.pause = func(wait time.Duration) { polls++; k.Skip(wait) }
	_, err := c.readyDaemon()
	var r *contract.Refusal
	if !errors.As(err, &r) || polls < int(joinWait/pollEvery) {
		t.Fatalf("err=%v after %d looks: the delay to be joined was not granted once `daemon start` returned", err, polls)
	}
}

func TestReadyDaemonJoinsAfterSlowDaemonStart(t *testing.T) {
	c := trialCodex(t, nil)
	c.home = t.TempDir()
	d := c.Daemon()
	k := newMovedClock()
	c.now = k.Now
	c.startDaemon = func() error { k.Skip(time.Hour); return nil }
	c.pause = func(time.Duration) {
		d.mu.Lock()
		d.ready = true
		d.mu.Unlock()
	}
	got, err := c.readyDaemon()
	if err != nil || got != d {
		t.Fatalf("err=%v", err)
	}
}

func TestReadyDaemonJoinsAfterColdStart(t *testing.T) {
	c := trialCodex(t, nil)
	k := newMovedClock()
	c.now = k.Now
	fake := fakeDaemon(t)
	d, held := heldClient(t, c, fake)
	held.next(t)
	joined := onJoined(d)
	c.pause = func(time.Duration) { await(t, joined) }
	c.startDaemon = func() error {
		k.Skip(time.Hour)
		socketFile(t, d.socket)
		return nil
	}
	got, err := c.readyDaemon()
	if err != nil || got != d {
		t.Fatalf("err=%v", err)
	}
	joinedComplete(t, d)
}

func TestReadyDaemonWakesClientHeldInBackoff(t *testing.T) {
	c := trialCodex(t, nil)
	c.startDaemon = func() error {
		t.Error("the daemon's socket is there: `daemon start` must not be asked")
		return errors.New("no daemon to start in this test")
	}
	socketFile(t, DaemonSocket(c.home))
	fake := fakeDaemon(t)
	tries := 0
	d, held := heldClient(t, c, func() (net.Conn, error) {
		tries++
		if tries == 1 {
			return nil, errors.New("refused")
		}
		return fake()
	})
	held.next(t)
	joined := onJoined(d)
	c.pause = func(time.Duration) { await(t, joined) }
	got, err := c.readyDaemon()
	if err != nil || got != d {
		t.Fatalf("err=%v", err)
	}
	joinedComplete(t, d)
}

func TestDeclaredPermissionMatchesSandbox(t *testing.T) {
	for _, value := range []string{"bypassPermissions", "full-access", "plan", "default", "nonsense"} {
		followed := (&Codex{}).PermissionEffect(value) == apiv3.PermissionFollowed
		if open := sandboxPolicy("/work/repo", value).Type == "dangerFullAccess"; open != followed {
			t.Errorf("%q: declared followed=%v, full access=%v", value, followed, open)
		}
	}
}
