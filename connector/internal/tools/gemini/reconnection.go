// contract.Reconnection via `agy login --no-browser` (agy 1.6.4: accounts.google.com link, stdin code, in-process PKCE; outcome from `agy login --status`).
package gemini

import (
	"bytes"
	"errors"
	"io"
	"net/url"
	"os/exec"
	"regexp"
	"strings"
	"sync"
	"time"

	"odea/connector/internal/contract"
)

var (
	loginLinkTimeout = 30 * time.Second // the link must appear
	loginTimeout     = 11 * time.Minute // beyond it, give up (Odea expires after 10 min without a code)
	loginAfterCode   = 90 * time.Second // the code pasted, the command concludes
)

var loginHosts = []string{"accounts.google.com"}

var (
	urlRe  = regexp.MustCompile(`https://[^\s"'<>]+`)
	reANSI = regexp.MustCompile(`\x1b\[[0-9;?<>=]*[ -/]*[@-~]|\x1b\][^\x07]*\x07`)
)

func LoginLink(output string) string {
	for _, rawURL := range urlRe.FindAllString(reANSI.ReplaceAllString(output, ""), -1) {
		parsed, err := url.Parse(rawURL)
		if err != nil || parsed.User != nil || !allowedLoginHost(parsed.Hostname()) {
			continue
		}
		return rawURL
	}
	return ""
}

func allowedLoginHost(host string) bool {
	host = strings.ToLower(host)
	for _, allowed := range loginHosts {
		if host == allowed {
			return true
		}
	}
	return false
}

func pasteableCode(code string) bool {
	if code == "" || len(code) > 2048 {
		return false
	}
	for _, r := range code {
		if r < 0x21 || r > 0x7e {
			return false
		}
	}
	return true
}

var loginCommand = func(bin string) []string { return []string{bin, "login", "--no-browser"} }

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

type loginProcess struct {
	stdin  io.WriteCloser
	output io.ReadCloser
	wait   func() error
	kill   func() error
}

func startLoginProcess(bin string) (loginProcess, error) {
	cmdl := loginCommand(bin)
	cmd := exec.Command(cmdl[0], cmdl[1:]...)
	outReader, outWriter := io.Pipe()
	cmd.Stdout, cmd.Stderr = outWriter, outWriter
	entry, err := cmd.StdinPipe()
	if err != nil {
		_ = outWriter.Close()
		_ = outReader.Close()
		return loginProcess{}, errors.New("cannot open stdin for \"agy login\"")
	}
	if err := cmd.Start(); err != nil {
		_ = outWriter.Close()
		_ = outReader.Close()
		return loginProcess{}, errors.New("\"agy login\" failed to start on this machine")
	}
	return loginProcess{
		stdin:  entry,
		output: outReader,
		wait: func() error {
			err := cmd.Wait()
			_ = outWriter.Close()
			return err
		},
		kill: func() error {
			if cmd.Process != nil {
				return cmd.Process.Kill()
			}
			return nil
		},
	}, nil
}

type agyLogin struct {
	a       *Agent
	killFn  func() error
	entry   io.WriteCloser
	output  *boundedOutput
	link    string
	end     chan contract.LoginOutcome
	exited  chan struct{}
	mu      sync.Mutex
	paste   bool
	abandon bool
}

func (a *Agent) Reconnect() (contract.Login, error) {
	bin := a.binary("")
	if bin == "" {
		return nil, errors.New("agy not found on this machine")
	}
	run := a.loginRunner
	if run == nil {
		run = startLoginProcess
	}
	proc, err := run(bin)
	if err != nil {
		return nil, err
	}
	output := &boundedOutput{}
	go func() {
		_, _ = io.Copy(output, proc.output)
		_ = proc.output.Close()
	}()
	login := &agyLogin{a: a, killFn: proc.kill, entry: proc.stdin, output: output,
		end: make(chan contract.LoginOutcome, 1), exited: make(chan struct{})}
	go func() {
		_ = proc.wait()
		close(login.exited)
	}()
	limit := time.After(loginLinkTimeout)
	for login.link == "" {
		select {
		case <-login.exited:
			return nil, errors.New("\"agy login\" exited without providing a link")
		case <-limit:
			login.kill()
			return nil, errors.New("\"agy login\" did not provide a link in time")
		case <-time.After(100 * time.Millisecond):
			login.link = LoginLink(output.String())
		}
	}
	go login.follow()
	return login, nil
}

func (l *agyLogin) Link() string                         { return l.link }
func (l *agyLogin) UserCode() string                     { return "" }
func (l *agyLogin) AwaitsCode() bool                     { return true }
func (l *agyLogin) Finish() <-chan contract.LoginOutcome { return l.end }

func (l *agyLogin) Paste(code string) error {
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

func (l *agyLogin) Abandon() {
	l.mu.Lock()
	l.abandon = true
	l.mu.Unlock()
	l.kill()
}

func (l *agyLogin) kill() {
	if l.killFn != nil {
		_ = l.killFn()
	}
}

func (l *agyLogin) follow() {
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

func (l *agyLogin) outcome() contract.LoginOutcome {
	l.mu.Lock()
	abandon, paste := l.abandon, l.paste
	l.mu.Unlock()
	if abandon {
		return contract.LoginOutcome{Message: "login cancelled"}
	}
	if !paste {
		return contract.LoginOutcome{Message: "login exited before code was entered"}
	}
	code, err := l.a.readLoginStatus()
	state := StateOfExit(code, err)
	l.a.cxmu.Lock()
	l.a.cx.note(state, time.Now())
	l.a.cxmu.Unlock()
	switch state {
	case contract.Connected:
		return contract.LoginOutcome{Connected: true, Message: "Gemini is reconnected"}
	case contract.Disconnected:
		return contract.LoginOutcome{Message: "code was not accepted (incomplete, expired, already used, or from another attempt): restart reconnection"}
	}
	return contract.LoginOutcome{Message: "login finished, but \"agy login --status\" is not responding"}
}
