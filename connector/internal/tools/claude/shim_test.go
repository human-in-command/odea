package claude

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"odea/connector/internal/contract"
)

type shimStartFakeService struct {
	env map[string]string
}

func (f *shimStartFakeService) Send(string, contract.Signal, time.Duration, bool) *contract.ShimReply {
	return contract.NewShimReply(map[string]any{"output": "Welcome", "env": f.env})
}

func (*shimStartFakeService) Unsubscribed(string) bool { return false }
func (*shimStartFakeService) Log(string)               {}

// On Windows, no PATH line: the HKCU Path is enough, and `C:\…:$PATH` would be
// wrong under Git Bash. Moved from `cmd/odea`.
func TestPathLine(t *testing.T) {
	if l := pathLine("linux", "/home/x/.local/bin", true, false); l != `export PATH="/home/x/.local/bin:$PATH"` {
		t.Fatalf("linux : %q", l)
	}
	for _, c := range []struct {
		goos            string
		exists, present bool
	}{{"windows", true, false}, {"linux", false, false}, {"linux", true, true}} {
		if l := pathLine(c.goos, `C:\Users\x\.odea\bin`, c.exists, c.present); l != "" {
			t.Fatalf("%+v : %q", c, l)
		}
	}
}

func TestShimStartWritesSessionProofToClaudeEnvFile(t *testing.T) {
	const proof = "AbCdEfGhIjKlMnOpQrStUvWxYz0123456789_-AbCdE"
	withProofFile := filepath.Join(t.TempDir(), "claude.env")
	var out1 strings.Builder
	code := shimStart(
		claudeHookInput{Present: true, SessionID: "sess-1", Cwd: "/srv/app"},
		map[string]string{"CLAUDE_PID": "4242", "CLAUDE_ENV_FILE": withProofFile, "PATH": "/bin"},
		&shimStartFakeService{env: map[string]string{
			"ODEA_SESSION_PROOF": proof,
			"ODEA_SESSION_CODE":  "dalor",
			"ODEA_SESSION_ID":    "61",
		}},
		&out1,
		machineWithoutAncestry{},
	)
	if code != 0 {
		t.Fatalf("code = %d", code)
	}
	raw, err := os.ReadFile(withProofFile)
	if err != nil {
		t.Fatal(err)
	}
	wantPrefix := "export ODEA_SESSION_ID=61\nexport ODEA_SESSION_CODE=dalor\nexport ODEA_SESSION_PROOF=" + proof + "\n"
	if !strings.HasPrefix(string(raw), wantPrefix) {
		t.Fatalf("env file =\n%s\nwant prefix:\n%s", raw, wantPrefix)
	}

	withoutProofFile := filepath.Join(t.TempDir(), "claude-no-proof.env")
	var out2 strings.Builder
	shimStart(
		claudeHookInput{Present: true, SessionID: "sess-2", Cwd: "/srv/app"},
		map[string]string{"CLAUDE_PID": "4242", "CLAUDE_ENV_FILE": withoutProofFile, "PATH": "/bin"},
		&shimStartFakeService{env: map[string]string{
			"ODEA_SESSION_ID":   "62",
			"ODEA_SESSION_CODE": "bivok",
		}},
		&out2,
		machineWithoutAncestry{},
	)
	raw2, err := os.ReadFile(withoutProofFile)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw2), "ODEA_SESSION_PROOF") {
		t.Fatalf("unexpected ODEA_SESSION_PROOF in env file: %s", raw2)
	}
}

func TestShimStartWritesSessionProofToOwnerOnlyFile(t *testing.T) {
	const proof = "AbCdEfGhIjKlMnOpQrStUvWxYz0123456789_-AbCdE"
	env := func(file string) map[string]string {
		return map[string]string{"CLAUDE_PID": "4242", "CLAUDE_ENV_FILE": file, "PATH": "/bin"}
	}
	service := &shimStartFakeService{env: map[string]string{
		"ODEA_SESSION_PROOF": proof,
		"ODEA_SESSION_CODE":  "dalor",
		"ODEA_SESSION_ID":    "61",
	}}
	mode := func(t *testing.T, path string) os.FileMode {
		t.Helper()
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		return info.Mode().Perm()
	}

	created := filepath.Join(t.TempDir(), "created.env")
	var out strings.Builder
	shimStart(claudeHookInput{Present: true, SessionID: "sess-3", Cwd: "/srv/app"}, env(created), service, &out, machineWithoutAncestry{})
	if runtime.GOOS != "windows" && mode(t, created) != 0o600 {
		t.Fatalf("new env file mode = %o, want 600", mode(t, created))
	}

	wider := filepath.Join(t.TempDir(), "wider.env")
	if err := os.WriteFile(wider, []byte("export KEEP=1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(wider, 0o644); err != nil {
		t.Fatal(err)
	}
	shimStart(claudeHookInput{Present: true, SessionID: "sess-4", Cwd: "/srv/app"}, env(wider), service, &out, machineWithoutAncestry{})
	if runtime.GOOS != "windows" && mode(t, wider) != 0o600 {
		t.Fatalf("existing wider env file mode = %o, want 600", mode(t, wider))
	}
	raw, err := os.ReadFile(wider)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(raw), "export KEEP=1\nexport ODEA_SESSION_ID=61\n") || !strings.Contains(string(raw), "export ODEA_SESSION_PROOF="+proof) {
		t.Fatalf("env file after append = %q", raw)
	}
}
