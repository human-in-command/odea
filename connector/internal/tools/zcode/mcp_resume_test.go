package zcode

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"odea/connector/internal/config"
	"odea/connector/internal/contract"
	"odea/connector/internal/mcpconf"
)

func zcodeWithGlobal(t *testing.T) *ZCode {
	t.Helper()
	home := t.TempDir()
	if err := os.MkdirAll(filepath.Join(home, ".agents"), 0o755); err != nil {
		t.Fatal(err)
	}
	raw := `{"mcpServers":{"unlisted":{"url":"https://example.com/mcp"}}}`
	if err := os.WriteFile(filepath.Join(home, ".agents", "mcp.json"), []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
	z := &ZCode{home: home, conf: &config.ToolConfig{}}
	z.WireAllowedGlobalMCPs([]string{})
	return z
}

// A resume runs the same global MCP check as a launch, before any engine.
func TestResumeRunsTheLaunchGlobalMCPCheck(t *testing.T) {
	z := zcodeWithGlobal(t)
	if err := z.checkGlobalMCP(); err == nil {
		t.Fatal("the launch check must refuse the unlisted global server")
	}
	_, orElse, err := z.startHold(&launchedConversation{Key: "session-1", Folder: t.TempDir()})
	if orElse != "mcp" || !mcpconf.IsGlobalRefusal(err) {
		t.Fatalf("resume: orElse=%q err=%v, want the MCP check refusal", orElse, err)
	}
}

// A refused resume keeps the conversation and its mailbox for as long as the
// refusal lasts, whatever words the server name carries, and the message leaves
// once the server is allowed.
func TestRefusedGlobalMCPKeepsTheHeldSessionWaiting(t *testing.T) {
	for _, name := range []string{"rogue", "forbidden", "unknown_model"} {
		t.Run(name, func(t *testing.T) {
			fake := newFakeEngine()
			z, l, r := holdBench(t, fake)
			z.home = t.TempDir()
			path := filepath.Join(z.home, ".agents", "mcp.json")
			if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
				t.Fatal(err)
			}
			raw := `{"mcpServers":{"` + name + `":{"command":"x"}}}`
			if err := os.WriteFile(path, []byte(raw), 0o600); err != nil {
				t.Fatal(err)
			}
			var events []contract.TurnResult
			z.OnTurn(func(e contract.TurnResult) { events = append(events, e) })
			var said []string
			z.Journal = func(s string) { said = append(said, s) }
			z.WireAllowedGlobalMCPs([]string{})
			message := depositMessage(t, l.unread, "hello")

			tries := maxResumeAttempts + 3
			for range tries {
				r.nextTry = time.Time{}
				z.handleHold(r, l)
			}
			if r.Terminated || r.Abandoned || r.resumeAttempts != 0 || len(fake.sends) != 0 {
				t.Fatalf("the session must wait: terminated=%v abandoned=%v attempts=%d sends=%v",
					r.Terminated, r.Abandoned, r.resumeAttempts, fake.sends)
			}
			if _, err := os.Stat(message); err != nil {
				t.Fatalf("the message must stay in the mailbox: %v", err)
			}
			if len(events) != tries {
				t.Fatalf("events = %d, want one failed turn per try (%d)", len(events), tries)
			}
			for _, e := range events {
				if e.GaveUp || e.First || !strings.Contains(e.Cause, name) || !strings.Contains(e.Cause, path) {
					t.Fatalf("want a retried failure naming the server and the file: %+v", e)
				}
			}
			if len(said) != 1 {
				t.Fatalf("the reason is journaled once: %q", said)
			}

			z.WireAllowedGlobalMCPs([]string{name})
			r.nextTry = time.Time{}
			z.handleHold(r, l)
			if len(fake.sends) != 1 || r.refusal != "" {
				t.Fatalf("an allowed server lets the message leave: sends=%v refusal=%q", fake.sends, r.refusal)
			}
		})
	}
}

// 401 and 403 refuse the resume as status codes, not as digits of a path, of a
// name or of a longer number.
func TestResumePossibleReadsStatusCodesAsWholeNumbers(t *testing.T) {
	for _, text := range []string{
		"cannot read /tmp/401/001/mcp.json",
		"cannot read /tmp/run/403",
		"cannot read /tmp/.401/mcp.json",
		"cannot read /tmp/403.d/mcp.json",
		"cannot read /tmp/TestResume401/001",
		"cannot read /tmp/TestResume2403981/001",
		"cannot read /tmp/run-401-b/mcp.json",
		"cannot read /tmp/run_403/mcp.json",
		`cannot read C:\Users\dev\401\mcp.json`,
		"cannot read mcp.403.json",
	} {
		if !resumePossible(errors.New(text)) {
			t.Errorf("a code inside a path is not a refusal: %s", text)
		}
	}
	for _, text := range []string{
		"401",
		"session/send: 401 Unauthorized",
		`{"status":401}`,
		"request failed with status code 403: x",
		"the provider answered (403).",
		"the provider answered 401.",
		"cannot read /tmp/401/mcp.json: HTTP 401",
	} {
		if resumePossible(errors.New(text)) {
			t.Errorf("a status code is a refusal: %s", text)
		}
	}
}
