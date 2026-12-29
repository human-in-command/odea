package connector

import (
	"bytes"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"odea/connector/internal/api"
	"odea/connector/internal/config"
	"odea/connector/internal/local"
	"odea/connector/internal/machine"
	"odea/connector/internal/sessionsecrets"
	"odea/shared/apiv3"
)

type secretTestRand struct {
	mu sync.Mutex
	n  byte
}

func (r *secretTestRand) Read(p []byte) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.n++
	for i := range p {
		p[i] = r.n + byte(i)
	}
	return len(p), nil
}

func TestConnectorSendsSessionSecretAndTouchesOnUse(t *testing.T) {
	now := time.Date(2026, 3, 1, 10, 0, 0, 0, time.UTC)
	storePath := filepath.Join(t.TempDir(), "state", "session_secrets.json")
	store := sessionsecrets.Open(sessionsecrets.Config{
		Path: storePath,
		Now:  func() time.Time { return now },
		Rand: &secretTestRand{},
	})
	pair, err := store.Prepare("claude-code", "k-protected")
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Confirm("claude-code", "k-protected", 42); err != nil {
		t.Fatal(err)
	}

	var seen []*http.Request
	before := api.Transport
	api.Transport = &http.Transport{}
	t.Cleanup(func() { api.Transport = before })
	api.Transport.RegisterProtocol("memory", inMemory(func(r *http.Request) (*http.Response, error) {
		seen = append(seen, r)
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": []string{"application/json"}},
			Body:       io.NopCloser(strings.NewReader(`{"ok":true}`)),
		}, nil
	}))

	var logs []string
	c := New(&config.MachineConfig{URL: "memory://odea.invalid"}, "tok", machine.LocalePath(), func(m string) {
		logs = append(logs, m)
	})
	c.Secrets = store

	now = now.Add(10 * 24 * time.Hour)
	if _, err := c.CallRaw("GET", "/api/v3/threads", nil, time.Second, 42); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Download("/api/v3/files/1", time.Second, 42, 1024); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Deposit("/api/v3/files", []byte("data"), "application/octet-stream", time.Second, 42); err != nil {
		t.Fatal(err)
	}
	if _, err := c.CallRaw("GET", "/api/v3/connector/config", nil, time.Second, 0); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Download("/api/v3/connector/blob", time.Second, 0, 1024); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Deposit("/api/v3/connector/blob", []byte("data"), "application/octet-stream", time.Second, 0); err != nil {
		t.Fatal(err)
	}
	if _, err := c.CallRaw("GET", "/api/v3/threads", nil, time.Second, 99); err != nil {
		t.Fatal(err)
	}

	if len(seen) != 7 {
		t.Fatalf("got %d requests, want 7", len(seen))
	}
	for i := 0; i < 3; i++ {
		if seen[i].Header.Get("X-Odea-Session") != "42" || seen[i].Header.Get(apiv3.SessionSecretHeader) != pair.Next.Reveal() {
			t.Fatalf("call %d headers = %v", i, seen[i].Header)
		}
	}
	for i := 3; i < 6; i++ {
		if seen[i].Header.Get(apiv3.SessionSecretHeader) != "" || seen[i].Header.Get("X-Odea-Session") != "" {
			t.Fatalf("machine call %d sent session headers = %v", i, seen[i].Header)
		}
	}
	if seen[6].Header.Get("X-Odea-Session") != "99" || seen[6].Header.Get(apiv3.SessionSecretHeader) != "" {
		t.Fatalf("unprotected session call headers = %v", seen[6].Header)
	}

	entry, ok, err := store.BySession(42)
	if err != nil || !ok || !entry.LastUsed.Equal(now) {
		t.Fatalf("LastUsed = %v (ok=%v err=%v), want %v", entry.LastUsed, ok, err, now)
	}
	for _, l := range logs {
		if strings.Contains(l, pair.Next.Reveal()) {
			t.Fatalf("log leaked secret: %s", l)
		}
	}
}

func TestPurgeSessionSecretsAtStartupKeepsOpenAndSkipsWhenUnreachable(t *testing.T) {
	now := time.Date(2026, 3, 1, 10, 0, 0, 0, time.UTC)
	storePath := filepath.Join(t.TempDir(), "state", "session_secrets.json")
	store := sessionsecrets.Open(sessionsecrets.Config{
		Path: storePath,
		Now:  func() time.Time { return now },
		Rand: &secretTestRand{},
	})
	for _, s := range []struct {
		key string
		id  int64
	}{{"closed-old", 1}, {"open-old", 2}, {"closed-fresh", 3}} {
		if _, err := store.Prepare("claude-code", s.key); err != nil {
			t.Fatal(err)
		}
		if err := store.Confirm("claude-code", s.key, s.id); err != nil {
			t.Fatal(err)
		}
	}
	now = now.Add(80 * 24 * time.Hour)
	if err := store.Touch(3); err != nil {
		t.Fatal(err)
	}
	now = now.Add(15 * 24 * time.Hour)

	failSessions := true
	before := api.Transport
	api.Transport = &http.Transport{}
	t.Cleanup(func() { api.Transport = before })
	api.Transport.RegisterProtocol("memory", inMemory(func(r *http.Request) (*http.Response, error) {
		if failSessions {
			return nil, io.ErrUnexpectedEOF
		}
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": []string{"application/json"}},
			Body:       io.NopCloser(strings.NewReader(`{"sessions":[{"session_id":2,"agent_type":"claude-code"}]}`)),
		}, nil
	}))

	c := New(&config.MachineConfig{URL: "memory://odea.invalid"}, "tok", machine.LocalePath(), func(string) {})
	c.Secrets = store

	c.PurgeSessionSecrets()
	if _, ok, _ := store.BySession(1); !ok {
		t.Fatal("purged while Odea was unreachable")
	}

	failSessions = false
	c.PurgeSessionSecrets()
	for id, want := range map[int64]bool{1: false, 2: true, 3: true} {
		if _, ok, _ := store.BySession(id); ok != want {
			t.Fatalf("session %d present = %v, want %v", id, ok, want)
		}
	}
}

func TestUnreadableSecretsFileNeverStopsConnectorOrLeaksContent(t *testing.T) {
	sec, err := apiv3.GenerateSessionSecret(bytes.NewReader(bytes.Repeat([]byte{7}, apiv3.SessionSecretBytes)))
	if err != nil {
		t.Fatal(err)
	}
	storePath := filepath.Join(t.TempDir(), "state", "session_secrets.json")
	if err := os.MkdirAll(filepath.Dir(storePath), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(storePath, []byte(`{"version":1,"corrupt":"`+sec.Reveal()), 0o600); err != nil {
		t.Fatal(err)
	}
	store := sessionsecrets.Open(sessionsecrets.Config{Path: storePath})

	before := api.Transport
	api.Transport = &http.Transport{}
	t.Cleanup(func() { api.Transport = before })
	api.Transport.RegisterProtocol("memory", inMemory(func(r *http.Request) (*http.Response, error) {
		if r.Header.Get(apiv3.SessionSecretHeader) != "" {
			t.Fatalf("unexpected secret header on corrupt store: %v", r.Header)
		}
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": []string{"application/json"}},
			Body:       io.NopCloser(strings.NewReader(`{"sessions":[]}`)),
		}, nil
	}))

	var logs []string
	c := New(&config.MachineConfig{URL: "memory://odea.invalid"}, "tok", machine.LocalePath(), func(m string) {
		logs = append(logs, m)
	})
	c.Secrets = store

	if _, err := c.CallRaw("GET", "/api/v3/threads", nil, time.Second, 42); err != nil {
		t.Fatalf("call failed on unreadable secrets file: %v", err)
	}
	c.PurgeSessionSecrets()
	if len(logs) < 2 {
		t.Fatalf("expected logs for read and purge errors, got %v", logs)
	}
	for _, l := range logs {
		if strings.Contains(l, sec.Reveal()) || strings.Contains(l, "corrupt") {
			t.Fatalf("log leaked file content: %s", l)
		}
	}
}

func TestSessionSecret401RefusalsDoNotWakeUpdateLoop(t *testing.T) {
	code := string(apiv3.CodeSessionSecretRequired)
	before := api.Transport
	api.Transport = &http.Transport{}
	t.Cleanup(func() { api.Transport = before })
	api.Transport.RegisterProtocol("memory", inMemory(func(r *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusUnauthorized,
			Header:     http.Header{"Content-Type": []string{"application/json"}},
			Body:       io.NopCloser(strings.NewReader(`{"error":"` + code + `","why":"refused","what_to_do":"retry"}`)),
		}, nil
	}))

	c := New(&config.MachineConfig{URL: "memory://odea.invalid"}, "tok", machine.LocalePath(), func(string) {})
	for _, refusalCode := range []apiv3.RefusalCode{apiv3.CodeSessionSecretRequired, apiv3.CodeSessionSecretInvalid} {
		code = string(refusalCode)
		for i := 0; i < AuthRefusedBeforeCheck; i++ {
			_, _ = c.CallRaw("GET", "/api/v3/threads", nil, time.Second, 42)
		}
		select {
		case <-c.UpdateWakeup():
			t.Fatalf("%s woke the update check", refusalCode)
		default:
		}
	}
}

func TestConnectorSessionProofAndRedactedErrors(t *testing.T) {
	storePath := filepath.Join(t.TempDir(), "state", "session_secrets.json")
	store := sessionsecrets.Open(sessionsecrets.Config{
		Path: storePath,
		Now:  func() time.Time { return time.Date(2026, 3, 1, 10, 0, 0, 0, time.UTC) },
		Rand: &secretTestRand{},
	})
	if _, err := store.Prepare("pi", "pi-job-1"); err != nil {
		t.Fatal(err)
	}
	entry, ok, err := store.ByKey("pi", "pi-job-1")
	if err != nil || !ok || entry.Proof.Empty() {
		t.Fatalf("entry missing proof: ok=%v err=%v", ok, err)
	}
	var logs []string
	c := New(&config.MachineConfig{URL: "memory://odea.invalid"}, "tok", machine.LocalePath(), func(m string) {
		logs = append(logs, m)
	})
	if got := c.SessionProof("pi", "pi-job-1", 0); got != "" {
		t.Fatalf("nil Secrets returned %q", got)
	}
	c.Secrets = store
	if got := c.SessionProof("pi", "pi-job-1", 0); got != entry.Proof.Reveal() {
		t.Fatalf("SessionProof = %q, want stored proof", got)
	}
	if got := c.SessionProof("pi", "missing", 99); got != "" {
		t.Fatalf("missing entry returned %q", got)
	}
	if err := os.WriteFile(storePath, []byte(`{"version":1,"broken":"`+entry.Proof.Reveal()), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := c.SessionProof("pi", "pi-job-1", 0); got != "" {
		t.Fatalf("corrupt store returned %q", got)
	}
	if len(logs) == 0 {
		t.Fatal("expected safe log line on unreadable store")
	}
	for _, l := range logs {
		if strings.Contains(l, entry.Proof.Reveal()) || strings.Contains(l, "broken") {
			t.Fatalf("log leaked secret or content: %s", l)
		}
	}
}

func TestConnectorSessionProtection(t *testing.T) {
	storePath := filepath.Join(t.TempDir(), "state", "session_secrets.json")
	store := sessionsecrets.Open(sessionsecrets.Config{
		Path: storePath,
		Now:  func() time.Time { return time.Date(2026, 3, 1, 10, 0, 0, 0, time.UTC) },
		Rand: &secretTestRand{},
	})
	if _, err := store.Prepare("claude-code", "k-pending"); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Prepare("claude-code", "k-confirmed"); err != nil {
		t.Fatal(err)
	}
	if err := store.Confirm("claude-code", "k-confirmed", 61); err != nil {
		t.Fatal(err)
	}
	confirmed, ok, err := store.BySession(61)
	if err != nil || !ok {
		t.Fatalf("BySession(61) ok=%v err=%v", ok, err)
	}
	var logs []string
	conn := New(&config.MachineConfig{URL: "memory://odea.invalid"}, "tok", machine.LocalePath(), func(m string) {
		logs = append(logs, m)
	})
	missingStore := sessionsecrets.Open(sessionsecrets.Config{
		Path: filepath.Join(t.TempDir(), "state", "missing.json"),
	})
	cases := []struct {
		name    string
		secrets *sessionsecrets.Store
		session int64
		want    local.ProtectionState
	}{
		{"nil secrets", nil, 61, local.ProtectionState{Status: local.ProtectionNone}},
		{"missing file", missingStore, 61, local.ProtectionState{Status: local.ProtectionNone}},
		{"session zero", store, 0, local.ProtectionState{Status: local.ProtectionNone}},
		{"unconfirmed session", store, 99, local.ProtectionState{Status: local.ProtectionNone}},
		{"protected session", store, 61, local.ProtectionState{Status: local.ProtectionProtected, Proof: confirmed.Proof.Reveal()}},
	}
	for _, c := range cases {
		conn.Secrets = c.secrets
		if got := conn.SessionProtection(c.session); got != c.want {
			t.Fatalf("%s: got %+v, want %+v", c.name, got, c.want)
		}
	}
	if err := os.WriteFile(storePath, []byte(`{"version":1,"broken":"`+confirmed.Proof.Reveal()), 0o600); err != nil {
		t.Fatal(err)
	}
	conn.Secrets = store
	if got := conn.SessionProtection(61); got != (local.ProtectionState{Status: local.ProtectionUnreadable}) {
		t.Fatalf("corrupt store: got %+v, want unreadable", got)
	}
	if len(logs) == 0 {
		t.Fatal("expected safe log line on unreadable store")
	}
	for _, l := range logs {
		if strings.Contains(l, confirmed.Proof.Reveal()) || strings.Contains(l, "broken") {
			t.Fatalf("log leaked secret or content: %s", l)
		}
	}
}
