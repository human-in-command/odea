// Package loginpilot runs a tool's login command and returns the https link it prints (on an allowed host), then waits for the command to exit.
// Nothing else from the output leaves the machine: it may carry the account's e-mail address or paths, so neither log nor server gets it.
// One login at a time per tool (Guard); the command is killed at the deadline or on abort, and waited for: no orphan.
package loginpilot

import (
	"bytes"
	"errors"
	"net/url"
	"os/exec"
	"regexp"
	"strings"
	"sync"
	"time"

	"odea/connector/internal/contract"
)

var (
	reURL  = regexp.MustCompile(`https://[^\s"'<>\x1b]+`)
	reANSI = regexp.MustCompile(`\x1b\[[0-9;?<>=]*[ -/]*[@-~]|\x1b\][^\x07]*\x07`)
)

// Only a host or a subdomain on a dot boundary is allowed: never `faux-z.ai` for `z.ai`.
func HostAllowed(h string, hosts []string) bool {
	h = strings.ToLower(strings.TrimSuffix(h, "."))
	for _, a := range hosts {
		if h == a || strings.HasSuffix(h, "."+a) {
			return true
		}
	}
	return false
}

func Link(output string, hosts []string) string {
	for _, u := range reURL.FindAllString(reANSI.ReplaceAllString(output, ""), -1) {
		p, err := url.Parse(u)
		if err != nil || p.Scheme != "https" || p.User != nil || !HostAllowed(p.Hostname(), hosts) {
			continue
		}
		return u
	}
	return ""
}

type Guard struct {
	mu     sync.Mutex
	active bool
}

func (g *Guard) take() bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.active {
		return false
	}
	g.active = true
	return true
}

func (g *Guard) release() {
	g.mu.Lock()
	g.active = false
	g.mu.Unlock()
}

type Spec struct {
	Name        string
	Argv        []string
	Env         []string
	Hosts       []string
	LinkTimeout time.Duration
	Timeout     time.Duration
	// The message is a sentence from the adapter, never the output: the output may carry the account's e-mail address.
	Conclude func(output string, succeeded bool) contract.LoginOutcome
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

type login struct {
	spec    Spec
	cmd     *exec.Cmd
	output  *boundedOutput
	link    string
	end     chan contract.LoginOutcome
	exited  chan struct{}
	err     error
	mu      sync.Mutex
	abandon bool
}

var pipeWait = 5 * time.Second

var ErrBusy = errors.New("a login is already in progress on this machine")

func Start(g *Guard, s Spec) (contract.Login, error) {
	if !g.take() {
		return nil, ErrBusy
	}
	cmd := exec.Command(s.Argv[0], s.Argv[1:]...)
	cmd.Env = s.Env
	output := &boundedOutput{}
	cmd.Stdout, cmd.Stderr = output, output
	// A grandchild that keeps the output open (Windows launcher, browser opener) would block Wait, and with it the guard.
	cmd.WaitDelay = pipeWait
	if err := cmd.Start(); err != nil {
		g.release()
		return nil, errors.New("\"" + s.Name + "\" failed to start on this machine")
	}
	l := &login{spec: s, cmd: cmd, output: output,
		end: make(chan contract.LoginOutcome, 1), exited: make(chan struct{})}
	go func() {
		l.err = cmd.Wait()
		g.release()
		close(l.exited)
	}()
	limit := time.After(s.LinkTimeout)
	for l.link == "" {
		select {
		case <-l.exited:
			return nil, errors.New("\"" + s.Name + "\" exited without providing a link" + OutputTail(output.String()))
		case <-limit:
			l.kill()
			return nil, errors.New("\"" + s.Name + "\" did not provide a link in time")
		case <-time.After(100 * time.Millisecond):
			l.link = Link(output.String(), s.Hosts)
		}
	}
	go l.follow()
	return l, nil
}

func (l *login) Link() string                         { return l.link }
func (l *login) UserCode() string                     { return "" }
func (l *login) AwaitsCode() bool                     { return false }
func (l *login) Finish() <-chan contract.LoginOutcome { return l.end }

func (l *login) Paste(string) error { return errors.New("this tool does not expect a code") }

func (l *login) Abandon() {
	l.mu.Lock()
	l.abandon = true
	l.mu.Unlock()
	l.kill()
}

func (l *login) kill() {
	if l.cmd.Process != nil {
		_ = l.cmd.Process.Kill()
	}
	<-l.exited
}

func (l *login) follow() {
	select {
	case <-l.exited:
	case <-time.After(l.spec.Timeout):
		l.kill()
		l.end <- contract.LoginOutcome{Message: "login did not complete in time on this machine"}
		return
	}
	l.mu.Lock()
	abandon := l.abandon
	l.mu.Unlock()
	if abandon {
		l.end <- contract.LoginOutcome{Message: "login cancelled"}
		return
	}
	l.end <- l.spec.Conclude(l.output.String(), l.err == nil)
}

// Kept short, and never a link: the tail is what reports an exit without one.
func OutputTail(out string) string {
	lines := strings.Split(strings.TrimSpace(out), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		l := strings.TrimSpace(lines[i])
		if l == "" || strings.Contains(l, "://") {
			continue
		}
		if r := []rune(l); len(r) > 300 {
			l = string(r[:300]) + "…"
		}
		return " : " + l
	}
	return ""
}
