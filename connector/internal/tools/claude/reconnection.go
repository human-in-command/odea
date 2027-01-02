// Measured on claude 2.1.323: `claude auth login` prints two links; the one for the machine's browser returns to localhost, so the displayed one is given.
// The code is read on stdin (a pipe works as well as a terminal); without a code the command waits forever, so the timeout is ours.
// The `--bg` daemon re-reads the credentials every 30 s: nothing to restart. The command's output never leaves the machine.
package claude

import (
	"bytes"
	"errors"
	"io"
	"net/url"
	"os"
	"os/exec"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"time"

	"odea/connector/internal/contract"
	"odea/connector/internal/machine"
	"odea/connector/internal/serverenv"
)

// The login timeouts (variables: tests shorten them).
var (
	loginLinkTimeout = 30 * time.Second
	loginTimeout     = 11 * time.Minute
	loginAfterCode   = 90 * time.Second
)

// hosts accepted for the login link (Odea checks them too).
var loginHosts = []string{"claude.com", "claude.ai", "anthropic.com"}

var (
	urlRe  = regexp.MustCompile(`https://[^\s"'<>]+`)
	reANSI = regexp.MustCompile(`\x1b\[[0-9;?<>=]*[ -/]*[@-~]|\x1b\][^\x07]*\x07`)
)

func LoginLink(output string) string {
	for _, u := range urlRe.FindAllString(reANSI.ReplaceAllString(output, ""), -1) {
		p, err := url.Parse(u)
		if err != nil || p.User != nil || !allowedHost(p.Hostname()) {
			continue
		}
		returned := p.Query().Get("redirect_uri")
		if returned == "" || strings.Contains(returned, "localhost") || strings.Contains(returned, "127.0.0.1") {
			continue
		}
		return u
	}
	return ""
}

func allowedHost(h string) bool {
	h = strings.ToLower(h)
	for _, a := range loginHosts {
		if h == a || strings.HasSuffix(h, "."+a) {
			return true
		}
	}
	return false
}

// Only the code enters the command: printable ASCII, no space.
func pasteableCode(code string) bool {
	if code == "" || len(code) > 512 {
		return false
	}
	for _, r := range code {
		if r < 0x21 || r > 0x7e {
			return false
		}
	}
	return true
}

var loginCommand = func(c *Claude) []string {
	bin := c.Binary()
	if bin == "" {
		bin = "claude"
	}
	return []string{bin, "auth", "login"}
}

type boundedOutput struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *boundedOutput) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.b.Len() < 1<<16 {
		s.b.Write(p)
	}
	return len(p), nil
}

func (s *boundedOutput) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

type claudeLogin struct {
	c       *Claude
	cmd     *exec.Cmd
	entry   io.WriteCloser
	output  *boundedOutput
	link    string
	end     chan contract.LoginOutcome
	exited  chan struct{}
	mu      sync.Mutex
	paste   bool
	abandon bool
}

func (c *Claude) Reconnect() (contract.Login, error) {
	cmdl := loginCommand(c)
	cmd := exec.Command(cmdl[0], cmdl[1:]...)
	env := serverenv.StripSecrets(os.Environ())
	if c.root != machine.Expand("~/.claude") {
		env = append(env, "CLAUDE_CONFIG_DIR="+c.root)
	}
	if runtime.GOOS != "windows" {
		// No browser on the machine: the displayed link is enough.
		env = append(env, "BROWSER=/bin/false")
	}
	cmd.Env = env
	output := &boundedOutput{}
	cmd.Stdout, cmd.Stderr = output, output
	entry, err := cmd.StdinPipe()
	if err != nil {
		return nil, errors.New("cannot open stdin for \"claude auth login\"")
	}
	if err := cmd.Start(); err != nil {
		return nil, errors.New("\"claude auth login\" failed to start on this machine")
	}
	l := &claudeLogin{c: c, cmd: cmd, entry: entry, output: output,
		end: make(chan contract.LoginOutcome, 1), exited: make(chan struct{})}
	go func() {
		_ = cmd.Wait()
		close(l.exited)
	}()
	limit := time.After(loginLinkTimeout)
	for l.link == "" {
		select {
		case <-l.exited:
			return nil, errors.New("\"claude auth login\" exited without providing a link")
		case <-limit:
			l.kill()
			return nil, errors.New("\"claude auth login\" did not provide a link in time")
		case <-time.After(100 * time.Millisecond):
			l.link = LoginLink(output.String())
		}
	}
	go l.follow()
	return l, nil
}

func (l *claudeLogin) Link() string     { return l.link }
func (l *claudeLogin) UserCode() string { return "" }
func (l *claudeLogin) AwaitsCode() bool { return true }
func (l *claudeLogin) Finish() <-chan contract.LoginOutcome {
	return l.end
}

func (l *claudeLogin) Paste(code string) error {
	code = strings.TrimSpace(code)
	if !pasteableCode(code) {
		return errors.New("unreadable code")
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.paste || l.abandon {
		return errors.New("login already finished")
	}
	l.paste = true
	if _, err := io.WriteString(l.entry, code+"\n"); err != nil {
		return errors.New("login is no longer reading stdin")
	}
	return nil
}

func (l *claudeLogin) Abandon() {
	l.mu.Lock()
	l.abandon = true
	l.mu.Unlock()
	l.kill()
}

func (l *claudeLogin) kill() {
	if l.cmd.Process != nil {
		_ = l.cmd.Process.Kill()
	}
}

func (l *claudeLogin) follow() {
	start := time.Now()
	for {
		l.mu.Lock()
		paste := l.paste
		l.mu.Unlock()
		limit := loginTimeout - time.Since(start)
		if paste {
			limit = min(limit, loginAfterCode)
		}
		select {
		case <-l.exited:
			l.end <- l.outcome()
			return
		case <-time.After(min(limit, time.Second)):
			if limit <= time.Second {
				l.kill()
				<-l.exited
				l.end <- contract.LoginOutcome{Message: "login did not complete in time on this machine"}
				return
			}
		}
	}
}

// The conclusion comes from `claude auth status`, never from the command's raw output.
func (l *claudeLogin) outcome() contract.LoginOutcome {
	l.mu.Lock()
	abandon, paste := l.abandon, l.paste
	l.mu.Unlock()
	if abandon {
		return contract.LoginOutcome{Message: "login cancelled"}
	}
	refused := strings.Contains(l.output.String(), "Login failed")
	l.c.lmu.Lock()
	l.c.authReadAt = time.Time{}
	l.c.lmu.Unlock()
	s, err := l.c.readAuthStatus()
	if err == nil && *s.LoggedIn && paste && !refused {
		l.c.lmu.Lock()
		l.c.authNotLoggedIn = false
		l.c.lmu.Unlock()
		m := "Claude is reconnected"
		if t, e := time.Parse(time.RFC3339, s.LoginExpiresAt); e == nil {
			m += " (login expires: " + t.Local().Format("2006-01-02") + ")"
		}
		return contract.LoginOutcome{Connected: true, Message: m}
	}
	switch {
	case refused:
		return contract.LoginOutcome{Message: "code was not accepted (incomplete, expired, already used, or from another attempt): restart reconnection"}
	case !paste:
		return contract.LoginOutcome{Message: "login exited before code was entered"}
	case err != nil:
		return contract.LoginOutcome{Message: "login finished, but \"claude auth status\" is not responding"}
	default:
		return contract.LoginOutcome{Message: "login finished, but Claude does not report being signed in"}
	}
}
