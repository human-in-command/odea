package opencode

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"odea/connector/internal/contract"
	"odea/connector/internal/tools/turnspine"
)

// fakeMachine: the machine of the tests.
type fakeMachine struct{ contract.Machine }

func (fakeMachine) Name() string { return "linux" }

// newTestAgent: an agent over the shared core, the opencode hooks wired, the
// wrap identity (a native binary) and the test clock behind the base's Sleep.
func newTestAgent() *Agent {
	a := &Agent{Core: turnspine.NewCore[*conversation](Tool, fakeMachine{}, nil, nil)}
	a.KeyRe = KeyRe
	a.Wrap = func(argv []string, _ *[]string) []string { return argv }
	a.Sleep = a.wait
	a.LaunchFile = nil // the tests replace Start with a fake turn
	a.wire()
	return a
}

// TestLaunchBriefNotDeliveredTwiceWhenStreamRacesDeclareAndEntries:
// reproduces #1155 — OpenDelivery opens inside Declare (before LaunchTurn),
// then Entered() drains q.entered before the stream delivers the brief, and
// the first turn completes immediately; the brief must never run a second turn.
func TestLaunchBriefNotDeliveredTwiceWhenStreamRacesDeclareAndEntries(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	bin := filepath.Join(dir, "opencode")
	if err := os.WriteFile(bin, []byte("opencode"), 0o600); err != nil {
		t.Fatal(err)
	}
	repo := filepath.Join(dir, "repo")
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatal(err)
	}

	a := newTestAgent()
	a.Home = dir
	a.TurnsFolder = filepath.Join(dir, "turns")
	a.FileState = filepath.Join(dir, "opencode.json")
	a.Trust = func(string) bool { return true }
	a.Checked = func(string) bool { return true }
	a.Candidates = func() []string { return []string{bin} }
	a.OffService = func(cmd []string, _ string) []string { return cmd }
	a.readModels = func(string, string) (string, error) { return zenVerbose, nil }
	a.GitRoot = func(string) string { return repo }
	a.WorkRoot = func(string) string { return repo }

	var q *turnspine.Queue[*conversation]
	a.Declare = func(sig contract.Signal) (contract.Declared, error) {
		// Declare opens delivery before returning, as Welcome.DeclareLaunched does.
		deliv, err := a.OpenDelivery(&contract.LocalSession{Key: sig.Key, SessionID: 42, WithSessionID: true}, sig)
		if err != nil {
			return contract.Declared{}, err
		}
		q = deliv.(*turnspine.Queue[*conversation])
		q.SetAfterFunc(func(time.Duration, func()) *time.Timer { return nil })
		// Deliverer's Entries loop ticks before the stream delivers the brief.
		q.Entered()
		return contract.Declared{SessionID: 42, Code: "fast", Welcome: "welcome"}, nil
	}

	starts := 0
	a.Start = func(_ []string, _ string, _ []string) (currentTurn, error) {
		starts++
		return newFakeTurn(`{"type":"step_finish","sessionID":"ses_fast123456","part":{"reason":"stop","tokens":{"input":1,"output":1}}}`, nil), nil
	}

	res, err := a.Launch(contract.Launch{
		BriefMsg:    197746,
		Binary:      bin,
		Folder:      repo,
		Repository:  "demo",
		Name:        "fast-launch",
		Instruction: "brief text",
		Model:       "opencode/zen-free",
	})
	if err != nil {
		t.Fatalf("Launch: %v", err)
	}
	a.Jobs.Wait()

	if q == nil {
		t.Fatal("queue not opened during Declare")
	}
	// Entries loop ticks after Launch (draining q.entered) before the stream delivers the brief.
	q.Entered()
	// Stream delivers the brief after Declare and Entries tick.
	if err := q.Deliver("brief text", &contract.DeliveryMessage{ID: "197746", Thread: "5224"}); err != nil {
		t.Fatal(err)
	}
	a.Jobs.Wait()

	if starts != 1 {
		t.Fatalf("starts = %d, want 1 (brief must not trigger a second turn)", starts)
	}
	if q.Pending() != 0 {
		t.Fatalf("pending = %d, want 0", q.Pending())
	}
	if got := q.Entered(); len(got) != 1 || got[0] != "197746" {
		t.Fatalf("entered = %v, want [197746] so server acknowledges it", got)
	}
	_ = res
}

func TestSessionProofInLaunchAndResumeEnv(t *testing.T) {
	t.Parallel()
	const proof = "opencode-proof-value-1"
	for _, withProof := range []bool{true, false} {
		dir := t.TempDir()
		bin := filepath.Join(dir, "opencode")
		if err := os.WriteFile(bin, []byte("opencode"), 0o755); err != nil {
			t.Fatal(err)
		}
		repo := filepath.Join(dir, "repo")
		if err := os.MkdirAll(repo, 0o755); err != nil {
			t.Fatal(err)
		}
		a := newTestAgent()
		a.Home = dir
		a.TurnsFolder = filepath.Join(dir, "turns")
		a.FileState = filepath.Join(dir, "opencode.json")
		a.Trust = func(string) bool { return true }
		a.Checked = func(string) bool { return true }
		a.Candidates = func() []string { return []string{bin} }
		a.OffService = func(cmd []string, _ string) []string { return cmd }
		a.readModels = func(string, string) (string, error) { return zenVerbose, nil }
		a.GitRoot = func(string) string { return repo }
		a.WorkRoot = func(string) string { return repo }
		a.Declare = func(sig contract.Signal) (contract.Declared, error) {
			return contract.Declared{SessionID: 42, Code: "demo", Welcome: "welcome"}, nil
		}
		if withProof {
			a.WireSessionProof(func(tool, key string, sid int64) string {
				if tool == Tool && key != "" && sid == 42 {
					return proof
				}
				return ""
			})
		}
		var launchEnv []string
		a.Start = func(_ []string, _ string, env []string) (currentTurn, error) {
			launchEnv = append([]string(nil), env...)
			return newFakeTurn(`{"type":"step_finish","sessionID":"ses_fast123456","part":{"reason":"stop","tokens":{"input":1,"output":1}}}`, nil), nil
		}
		sl, err := a.Launch(contract.Launch{
			Binary:      bin,
			Folder:      repo,
			Instruction: "hi",
			Model:       "opencode/zen-free",
		})
		if err != nil {
			t.Fatalf("Launch: %v", err)
		}
		a.Jobs.Wait()
		if got := slices.Contains(launchEnv, "ODEA_SESSION_PROOF="+proof); got != withProof {
			t.Fatalf("launch withProof=%v: hasProof=%v", withProof, got)
		}
		a.Mu.Lock()
		c := a.Convs[sl.SessionKey]
		c.Conversation = "ses_fast123456"
		a.Mu.Unlock()
		prep, outcome, ok := a.prepareTurn(sl.SessionKey, []turnspine.Entry{{ID: "m1", Thread: "1", Text: "next"}})
		if !ok {
			t.Fatalf("prepareTurn failed: outcome=%d", outcome)
		}
		if got := slices.Contains(prep.Env, "ODEA_SESSION_PROOF="+proof); got != withProof {
			t.Fatalf("resume withProof=%v: hasProof=%v", withProof, got)
		}
	}
}
