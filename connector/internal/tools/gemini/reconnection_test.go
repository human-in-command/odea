package gemini

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"odea/connector/internal/contract"
)

func TestStateOfExit(t *testing.T) {
	for _, c := range []struct {
		code int
		err  error
		want string
	}{
		{0, nil, contract.Connected},
		{1, nil, contract.Disconnected},
		{2, nil, contract.Unknown},
		{-1, os.ErrNotExist, contract.Unknown},
	} {
		if got := StateOfExit(c.code, c.err); got != c.want {
			t.Errorf("StateOfExit(%d,%v)=%s, want %s", c.code, c.err, got, c.want)
		}
	}
}

func TestLoginLinkHostFilter(t *testing.T) {
	ok := "Open this URL:\n\n  https://accounts.google.com/o/oauth2/auth?x=1&redirect_uri=https%3A%2F%2Fantigravity.google%2Foauth-callback\n\nPaste"
	if LoginLink(ok) == "" {
		t.Fatal("accounts.google.com link refused")
	}
	for _, bad := range []string{
		"https://evil.example/o/oauth2/auth",
		"https://accounts.google.com.evil.example/x",
		"https://user@accounts.google.com/x",
		"http://accounts.google.com/x",
		"https://notaccounts.google.com/x",
		"no link here",
	} {
		if got := LoginLink(bad); got != "" {
			t.Errorf("link %q accepted: %q", bad, got)
		}
	}
}

func TestPasteableCode(t *testing.T) {
	if !pasteableCode("4/abc-DEF_1") || !pasteableCode("https://antigravity.google/oauth-callback?code=a&state=b") {
		t.Error("valid code refused")
	}
	for _, bad := range []string{"", "a b", "a\nb", "é", strings.Repeat("a", 3000)} {
		if pasteableCode(bad) {
			t.Errorf("%q accepted", bad)
		}
	}
}

func TestConnectionCacheNote(t *testing.T) {
	var cache connectionCache
	baseTime := time.Now()
	cache.note(contract.Disconnected, baseTime)
	if cache.state != contract.Disconnected || !cache.since.Equal(baseTime) || cache.step() != time.Minute {
		t.Fatalf("disconnected: %+v", cache)
	}
	cache.note(contract.Disconnected, baseTime.Add(time.Minute))
	if !cache.since.Equal(baseTime) || cache.step() != 2*time.Minute {
		t.Fatalf("still disconnected: %+v", cache)
	}
	cache.note(contract.Unknown, baseTime.Add(2*time.Minute))
	if cache.state != contract.Disconnected {
		t.Fatal("unknown must change nothing")
	}
	cache.note(contract.Connected, baseTime.Add(3*time.Minute))
	if cache.state != contract.Connected || !cache.since.IsZero() || cache.step() != loggedInStatus {
		t.Fatalf("connected: %+v", cache)
	}
}

func TestConnectionReportsExitCodeOnly(t *testing.T) {
	agent := &Agent{}
	bin := filepath.Join(t.TempDir(), "agy")
	if err := os.WriteFile(bin, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	agent.candidates = func() []string { return []string{bin} }
	called := make(chan struct{})
	var once sync.Once
	agent.loginStatus = func(string) (int, error) {
		once.Do(func() { close(called) })
		return 1, nil
	}
	if state := agent.Connection(); state.State != contract.Unknown {
		t.Fatalf("first read is background: %+v", state)
	}
	select {
	case <-called:
	case <-time.After(5 * time.Second):
		t.Fatal("loginStatus never called")
	}
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if state := agent.Connection(); state.State == contract.Disconnected {
			if state.Since.IsZero() || state.Reason == "" || strings.Contains(state.Reason, "@") {
				t.Fatalf("bad state: %+v", state)
			}
			return
		}
		runtime.Gosched()
	}
	t.Fatal("never disconnected")
}

var (
	_ contract.Connection   = (*Agent)(nil)
	_ contract.Reconnection = (*Agent)(nil)
)
