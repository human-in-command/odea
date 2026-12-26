package sessionsecrets

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

type counterReader struct {
	mu sync.Mutex
	n  byte
}

func (c *counterReader) Read(p []byte) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.n++
	for i := range p {
		p[i] = c.n + byte(i)
	}
	return len(p), nil
}

type clock struct{ t time.Time }

func (c *clock) now() time.Time { return c.t }

func newStore(t *testing.T) (*Store, *clock, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "state", "session_secrets.json")
	clk := &clock{t: time.Date(2026, 1, 10, 12, 0, 0, 0, time.UTC)}
	return Open(Config{Path: path, Now: clk.now, Rand: &counterReader{}}), clk, path
}

func TestPrepareTwiceReturnsSamePair(t *testing.T) {
	s, _, _ := newStore(t)
	a, err := s.Prepare("tool-a", "k1")
	if err != nil {
		t.Fatal(err)
	}
	b, err := s.Prepare("tool-a", "k1")
	if err != nil {
		t.Fatal(err)
	}
	if a != b || a.Next.Empty() || !a.Previous.Empty() {
		t.Fatal("repeated preparation changed the pair")
	}
}

func TestConcurrentPrepareReturnsSamePair(t *testing.T) {
	s, _, _ := newStore(t)
	const n = 16
	pairs := make([]Pair, n)
	errs := make([]error, n)
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			pairs[i], errs[i] = s.Prepare("tool-a", "k1")
		}()
	}
	wg.Wait()
	for i := range pairs {
		if errs[i] != nil || pairs[i] != pairs[0] {
			t.Fatalf("call %d differs (err %v)", i, errs[i])
		}
	}
}

func TestPreparedPairSurvivesRestart(t *testing.T) {
	s, clk, path := newStore(t)
	first, _ := s.Prepare("tool-a", "k1")
	reopened := Open(Config{Path: path, Now: clk.now, Rand: &counterReader{n: 100}})
	again, err := reopened.Prepare("tool-a", "k1")
	if err != nil || again != first {
		t.Fatalf("pair changed across restart (err %v)", err)
	}
	if err := reopened.Confirm("tool-a", "k1", 7); err != nil {
		t.Fatal(err)
	}
	e, ok, _ := Open(Config{Path: path}).ByKey("tool-a", "k1")
	if !ok || e.Current != first.Next || !e.Pending.Empty() || e.Session != 7 {
		t.Fatal("confirmed entry not read back")
	}
}

func TestPrepareAfterConfirmChainsPrevious(t *testing.T) {
	s, _, _ := newStore(t)
	first, _ := s.Prepare("t", "k")
	if err := s.Confirm("t", "k", 1); err != nil {
		t.Fatal(err)
	}
	second, err := s.Prepare("t", "k")
	if err != nil {
		t.Fatal(err)
	}
	if second.Previous != first.Next || second.Next == first.Next {
		t.Fatal("previous secret not chained")
	}
	e, _, _ := s.ByKey("t", "k")
	proof := e.Proof
	if proof.Empty() || proof == first.Next || proof == second.Next {
		t.Fatal("terminal proof missing or equal to a secret")
	}
	_ = s.Abandon("t", "k", 0)
	e, _, _ = s.ByKey("t", "k")
	if e.Proof != proof {
		t.Fatal("proof changed")
	}
}

func TestAbandonKeepsCurrent(t *testing.T) {
	s, _, _ := newStore(t)
	first, _ := s.Prepare("t", "k")
	_ = s.Confirm("t", "k", 1)
	_, _ = s.Prepare("t", "k")
	if err := s.Abandon("t", "k", 2); err != nil {
		t.Fatal(err)
	}
	e, _, _ := s.ByKey("t", "k")
	if e.Current != first.Next || !e.Pending.Empty() || e.Session != 2 {
		t.Fatal("abandon did not keep the current secret")
	}
}

func TestSettleWithoutPrepareRefused(t *testing.T) {
	s, _, _ := newStore(t)
	if err := s.Confirm("t", "k", 1); !errors.Is(err, ErrNothingPrepared) {
		t.Fatalf("confirm: %v", err)
	}
	_, _ = s.Prepare("t", "k")
	_ = s.Confirm("t", "k", 1)
	if err := s.Abandon("t", "k", 1); !errors.Is(err, ErrNothingPrepared) {
		t.Fatalf("abandon: %v", err)
	}
}

func TestToolsWithSameKeyAreSeparate(t *testing.T) {
	s, _, _ := newStore(t)
	a, _ := s.Prepare("tool-a", "k")
	b, _ := s.Prepare("tool-b", "k")
	if a.Next == b.Next {
		t.Fatal("two tools share a secret")
	}
	_ = s.Confirm("tool-a", "k", 1)
	e, _, _ := s.ByKey("tool-b", "k")
	if !e.Current.Empty() {
		t.Fatal("confirm crossed tools")
	}
}

func TestLookups(t *testing.T) {
	s, _, _ := newStore(t)
	if _, ok, err := s.BySession(5); ok || err != nil {
		t.Fatal("empty store found a session")
	}
	_, _ = s.Prepare("t", "k")
	_ = s.Confirm("t", "k", 5)
	if e, ok, _ := s.BySession(5); !ok || e.Key != "k" {
		t.Fatal("BySession failed")
	}
	if _, ok, _ := s.BySession(0); ok {
		t.Fatal("session 0 must never match")
	}
	if _, ok, _ := s.ByKey("t", "other"); ok {
		t.Fatal("unknown key found")
	}
}

func TestUnusableFilesAreRefusedAndKept(t *testing.T) {
	cases := map[string]string{
		"empty": "", "garbage": "not json", "truncated": `{"version":1,"entries":[{"tool":"t"`,
		"version": `{"version":2,"entries":[]}`, "no version": `{"entries":[]}`,
	}
	for name, content := range cases {
		t.Run(name, func(t *testing.T) {
			s, _, path := newStore(t)
			if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
				t.Fatal(err)
			}
			if _, err := s.Prepare("t", "k"); !errors.Is(err, ErrUnreadable) {
				t.Fatalf("prepare: %v", err)
			}
			if _, _, err := s.ByKey("t", "k"); !errors.Is(err, ErrUnreadable) {
				t.Fatalf("lookup: %v", err)
			}
			if _, err := s.Purge(nil); !errors.Is(err, ErrUnreadable) {
				t.Fatalf("purge: %v", err)
			}
			got, _ := os.ReadFile(path)
			if string(got) != content {
				t.Fatal("an unusable file was overwritten")
			}
		})
	}
}

func TestMissingFileIsEmptyAndCreatedOnPrepare(t *testing.T) {
	s, _, path := newStore(t)
	if _, ok, err := s.ByKey("t", "k"); ok || err != nil {
		t.Fatal("missing file should read as empty")
	}
	if _, err := os.Stat(path); err == nil {
		t.Fatal("a read created the file")
	}
	if _, err := s.Prepare("t", "k"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatal("prepare did not write before returning")
	}
}

func TestFileModeIs0600(t *testing.T) {
	s, _, path := newStore(t)
	_, _ = s.Prepare("t", "k")
	st, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && st.Mode().Perm() != 0o600 {
		t.Fatalf("mode = %v", st.Mode().Perm())
	}
}

func TestWriteFailureGivesErrorWithoutSecret(t *testing.T) {
	s, _, path := newStore(t)
	s.write = func(string, []byte, os.FileMode) error { return errors.New("disk says no: " + path) }
	_, err := s.Prepare("t", "k")
	if !errors.Is(err, ErrUnwritable) || strings.Contains(err.Error(), "disk says no") {
		t.Fatalf("err = %v", err)
	}
}

func TestErrorsNeverContainSecrets(t *testing.T) {
	s, _, path := newStore(t)
	p, _ := s.Prepare("t", "k")
	_ = os.WriteFile(path, []byte(`{"version":1,"entries":[{"current":"`+p.Next.Reveal()+`"`), 0o600)
	_, err := s.Prepare("t", "k")
	if err == nil || strings.Contains(err.Error(), p.Next.Reveal()) {
		t.Fatalf("err = %v", err)
	}
}

func TestPurgeAtNinetyDays(t *testing.T) {
	s, clk, _ := newStore(t)
	start := clk.t
	for _, k := range []string{"old", "edge", "young", "open", "pending"} {
		_, _ = s.Prepare("t", k)
	}
	_ = s.Confirm("t", "old", 1)
	_ = s.Confirm("t", "edge", 2)
	_ = s.Confirm("t", "open", 3)
	_ = s.Confirm("t", "young", 4)
	// "pending" stays prepared, never confirmed.

	// Refresh "young" 89 days later; the others age.
	clk.t = start.Add(89 * 24 * time.Hour)
	if err := s.Touch(4); err != nil {
		t.Fatal(err)
	}
	if n, err := s.Purge(func(int64) bool { return false }); n != 0 || err != nil {
		t.Fatalf("purged %d entries one day early (%v)", n, err)
	}
	clk.t = start.Add(90 * 24 * time.Hour)
	n, err := s.Purge(func(sess int64) bool { return sess == 3 })
	if err != nil || n != 3 {
		t.Fatalf("purged %d (%v), want old, edge and pending", n, err)
	}
	for k, want := range map[string]bool{"old": false, "edge": false, "pending": false, "open": true, "young": true} {
		if _, ok, _ := s.ByKey("t", k); ok != want {
			t.Fatalf("entry %s present = %v", k, ok)
		}
	}
}

func TestPurgeNilPredicateKeepsNothingOpen(t *testing.T) {
	s, clk, _ := newStore(t)
	_, _ = s.Prepare("t", "k")
	_ = s.Confirm("t", "k", 1)
	clk.t = clk.t.Add(200 * 24 * time.Hour)
	if n, _ := s.Purge(nil); n != 1 {
		t.Fatalf("purged %d", n)
	}
}

func TestTouchUnknownSessionIsIgnored(t *testing.T) {
	s, _, path := newStore(t)
	if err := s.Touch(9); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); err == nil {
		t.Fatal("touch created a file")
	}
}

func TestProofLookupByKeyAndSessionFallback(t *testing.T) {
	s, _, path := newStore(t)
	if _, ok, err := s.Proof("tool-a", "k1", 5); ok || err != nil {
		t.Fatalf("empty store: ok=%v err=%v", ok, err)
	}
	if _, err := s.Prepare("tool-a", "k1"); err != nil {
		t.Fatal(err)
	}
	if err := s.Abandon("tool-a", "k1", 0); err != nil {
		t.Fatal(err)
	}
	wantKey, _, _ := s.ByKey("tool-a", "k1")
	p, ok, err := s.Proof("tool-a", "k1", 0)
	if err != nil || !ok || p != wantKey.Proof || p.Empty() {
		t.Fatalf("proof by key after abandon: ok=%v err=%v", ok, err)
	}
	if _, err := s.Prepare("tool-b", "k2"); err != nil {
		t.Fatal(err)
	}
	if err := s.Confirm("tool-b", "k2", 42); err != nil {
		t.Fatal(err)
	}
	wantSess, _, _ := s.BySession(42)
	p2, ok, err := s.Proof("", "", 42)
	if err != nil || !ok || p2 != wantSess.Proof {
		t.Fatalf("proof by session fallback: ok=%v err=%v", ok, err)
	}
	if _, ok, err := s.Proof("tool-a", "missing", 999); ok || err != nil {
		t.Fatalf("unknown entry: ok=%v err=%v", ok, err)
	}
	if err := os.WriteFile(path, []byte(`{"version":1,"corrupt":"`+p.Reveal()), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := s.Proof("tool-a", "k1", 0); ok || !errors.Is(err, ErrUnreadable) || strings.Contains(err.Error(), p.Reveal()) {
		t.Fatalf("corrupt file: ok=%v err=%v", ok, err)
	}
}
