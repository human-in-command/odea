package installation

import (
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"odea/connector/internal/api"
	"odea/connector/internal/sessionsecrets"
	"odea/connector/internal/state"
	"odea/shared/apiv3"
)

type uninstallRT func(*http.Request) (*http.Response, error)

func (f uninstallRT) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestDetachSessionsSendsSessionSecretOnlyForProtectedSessions(t *testing.T) {
	ch := state.For(t.TempDir(), "linux")
	for _, dir := range []string{ch.Folder, ch.State} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(ch.Token, []byte("tok\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(ch.Config, []byte(`{"url":"memory://odea.invalid"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(ch.Deliveries, []byte(`{"sessions":[{"session_id":11},{"session_id":12}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	store := sessionsecrets.Open(sessionsecrets.Config{Path: ch.Secrets})
	pair, err := store.Prepare("claude-code", "k-11")
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Confirm("claude-code", "k-11", 11); err != nil {
		t.Fatal(err)
	}

	gotHeaders := map[string]string{}
	before := api.Transport
	api.Transport = &http.Transport{}
	t.Cleanup(func() { api.Transport = before })
	api.Transport.RegisterProtocol("memory", uninstallRT(func(r *http.Request) (*http.Response, error) {
		gotHeaders[filepath.Base(r.URL.Path)] = r.Header.Get(apiv3.SessionSecretHeader)
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": []string{"application/json"}},
			Body:       io.NopCloser(strings.NewReader(`{"ok":true}`)),
		}, nil
	}))

	detachSessions(ch)
	if gotHeaders["11"] != pair.Next.Reveal() {
		t.Fatalf("session 11 secret header mismatch")
	}
	if gotHeaders["12"] != "" {
		t.Fatalf("unprotected session 12 received unexpected secret header")
	}
}
