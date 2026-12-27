package gemini

import (
	"bufio"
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

func fakeLoginAgent(t *testing.T, status int) (*Agent, *bool) {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "agy")
	if err := os.WriteFile(bin, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	killed := false
	agent := &Agent{}
	agent.candidates = func() []string { return []string{bin} }
	agent.loginStatus = func(string) (int, error) { return status, nil }
	agent.loginRunner = func(string) (loginProcess, error) {
		inReader, inWriter := io.Pipe()
		outReader, outWriter := io.Pipe()
		done := make(chan struct{})
		var once sync.Once
		finish := func() {
			once.Do(func() {
				_ = outWriter.Close()
				close(done)
			})
		}
		go func() {
			_, _ = io.WriteString(outWriter, "Open this URL in a browser to sign in with Google:\n")
			_, _ = io.WriteString(outWriter, "  https://accounts.google.com/o/oauth2/auth?state=s\n")
			_, _ = io.WriteString(outWriter, "Paste the authorization code (or full callback URL) and press Enter:\n")
			line, err := bufio.NewReader(inReader).ReadString('\n')
			if err == nil && strings.TrimSpace(line) != "good" {
				_, _ = io.WriteString(outWriter, "Error: token exchange failed: secret@example.com\n")
			}
			finish()
		}()
		return loginProcess{
			stdin:  inWriter,
			output: outReader,
			wait: func() error {
				<-done
				return nil
			},
			kill: func() error {
				killed = true
				_ = inReader.Close()
				finish()
				return errors.New("killed")
			},
		}, nil
	}
	return agent, &killed
}

func waitOutcome(t *testing.T, login contract.Login) contract.LoginOutcome {
	t.Helper()
	select {
	case outcome := <-login.Finish():
		return outcome
	case <-time.After(5 * time.Second):
		t.Fatal("login did not finish")
	}
	return contract.LoginOutcome{}
}

func TestReconnectPasteConcludesByStatus(t *testing.T) {
	agent, _ := fakeLoginAgent(t, 0)
	login, err := agent.Reconnect()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(login.Link(), "https://accounts.google.com/") || !login.AwaitsCode() {
		t.Fatalf("link %q", login.Link())
	}
	if err := login.Paste("good"); err != nil {
		t.Fatal(err)
	}
	if outcome := waitOutcome(t, login); !outcome.Connected {
		t.Fatalf("outcome %+v", outcome)
	}
	if agent.cx.state != contract.Connected {
		t.Fatal("state not refreshed")
	}
}

func TestReconnectWrongCodeNeverLeaksOutput(t *testing.T) {
	agent, _ := fakeLoginAgent(t, 1)
	login, err := agent.Reconnect()
	if err != nil {
		t.Fatal(err)
	}
	_ = login.Paste("bad")
	outcome := waitOutcome(t, login)
	if outcome.Connected || outcome.Message == "" || strings.Contains(outcome.Message, "example.com") || strings.Contains(outcome.Message, "token exchange") {
		t.Fatalf("outcome %+v", outcome)
	}
}

func TestReconnectExitWithoutCodeIsNotConnected(t *testing.T) {
	agent, _ := fakeLoginAgent(t, 0)
	login, err := agent.Reconnect()
	if err != nil {
		t.Fatal(err)
	}
	_ = login.(*agyLogin).entry.Close()
	if outcome := waitOutcome(t, login); outcome.Connected {
		t.Fatalf("outcome %+v", outcome)
	}
}

func TestReconnectAbandonKillsProcess(t *testing.T) {
	agent, killed := fakeLoginAgent(t, 0)
	login, err := agent.Reconnect()
	if err != nil {
		t.Fatal(err)
	}
	login.Abandon()
	if outcome := waitOutcome(t, login); outcome.Connected || outcome.Message != "login cancelled" {
		t.Fatalf("outcome %+v", outcome)
	}
	if !*killed {
		t.Fatal("process not killed")
	}
	if err := login.Paste("good"); err == nil {
		t.Fatal("paste after abandon accepted")
	}
}
