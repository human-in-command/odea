package turnspine

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode"
)

type Bounded struct {
	mu     sync.Mutex
	b      strings.Builder
	max    int
	notify chan struct{}
}

func (t *Bounded) Write(p []byte) (int, error) {
	t.mu.Lock()
	t.b.Write(p)
	if t.b.Len() > t.max {
		s := t.b.String()
		t.b.Reset()
		t.b.WriteString(s[len(s)-t.max:])
	}
	ch := t.notify
	t.mu.Unlock()
	if ch != nil {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
	return len(p), nil
}

func (t *Bounded) String() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.b.String()
}

type Process struct {
	cmd        *exec.Cmd
	output     *Bounded
	errs       *Bounded
	outputPath string
	errorsPath string
	done       chan struct{}
	err        error
}

var OutputsWait = 5 * time.Second

// Stdin is a file or nothing, never a pipe left open: `opencode run` waits forever on one.
func newCommand(argv []string, folder string, env []string, input string) (*exec.Cmd, func(), error) {
	command := exec.Command(argv[0], argv[1:]...)
	command.Dir, command.Env = folder, env
	if input == "" {
		return command, func() {}, nil
	}
	file, err := os.Open(input)
	if err != nil {
		return nil, nil, err
	}
	command.Stdin = file
	return command, func() { _ = file.Close() }, nil
}

func Start(argv []string, folder string, env []string, input string) (Turn, error) {
	c, closeInput, err := newCommand(argv, folder, env, input)
	if err != nil {
		return nil, err
	}
	defer closeInput()
	c.WaitDelay = OutputsWait
	t := &Process{cmd: c, output: &Bounded{max: 1 << 20, notify: make(chan struct{}, 1)},
		errs: &Bounded{max: 64 << 10}, done: make(chan struct{})}
	c.Stdout, c.Stderr = t.output, t.errs
	Prepare(c)
	if err := c.Start(); err != nil {
		return nil, err
	}
	go func() {
		t.err = c.Wait()
		close(t.done)
	}()
	return t, nil
}

func StartOnFiles(argv []string, folder string, env []string, input, output, errs string) (Turn, error) {
	// O_APPEND with O_TRUNC: a late writer cannot overwrite what was appended.
	so, err := os.OpenFile(output, os.O_WRONLY|os.O_CREATE|os.O_TRUNC|os.O_APPEND, 0o600)
	if err != nil {
		return nil, err
	}
	se, err := os.OpenFile(errs, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		_ = so.Close()
		return nil, err
	}
	c, closeInput, err := newCommand(argv, folder, env, input)
	if err != nil {
		_ = so.Close()
		_ = se.Close()
		_ = os.Remove(output)
		_ = os.Remove(errs)
		return nil, err
	}
	defer closeInput()
	c.Stdout, c.Stderr = so, se
	t := &Process{cmd: c, outputPath: output, errorsPath: errs, done: make(chan struct{})}
	Prepare(c)
	if err := c.Start(); err != nil {
		_ = so.Close()
		_ = se.Close()
		_ = os.Remove(output)
		_ = os.Remove(errs)
		return nil, err
	}
	_ = so.Close()
	_ = se.Close()
	go func() {
		t.err = c.Wait()
		if c.Process != nil {
			WaitWriters(c.Process.Pid)
		}
		close(t.done)
	}()
	return t, nil
}

func (t *Process) Finished() <-chan struct{} { return t.done }

func (t *Process) Result() (string, error) {
	<-t.done
	if t.outputPath != "" {
		return ReadQueue(t.outputPath, 1<<20), t.err
	}
	return t.output.String(), t.err
}

func (t *Process) Errors() string {
	<-t.done
	if t.errorsPath != "" {
		return ReadQueue(t.errorsPath, 64<<10)
	}
	return t.errs.String()
}

func (t *Process) Fingerprint() (int, string, string) {
	pid := 0
	if t.cmd != nil && t.cmd.Process != nil {
		pid = t.cmd.Process.Pid
	}
	return pid, t.outputPath, t.errorsPath
}

func (t *Process) Active() bool {
	select {
	case <-t.done:
		return false
	default:
	}
	return ActiveTree(t.cmd)
}

func (t *Process) Stop() error {
	select {
	case <-t.done:
		return nil
	default:
	}
	return StopTree(t.cmd, t.done)
}

var reAnsi = regexp.MustCompile(`\x1b\[[0-9;?]*[ -/]*[@-~]|\x1b\][^\x07\x1b]*(\x07|\x1b\\)?`)

const frame = "│┃║|╭╮╰╯┌┐└┘╔╗╚╝─━═ \t"

func StripANSI(s string) string { return reAnsi.ReplaceAllString(s, "") }

func Summary(s, fallback string) string {
	s = strings.Join(strings.Fields(s), " ")
	if s == "" {
		return fallback
	}
	if r := []rune(s); len(r) > 160 {
		return string(r[:160]) + "…"
	}
	return s
}

func isLogLine(l string) bool {
	return strings.HasPrefix(l, "level=") || strings.HasPrefix(l, "timestamp=") && strings.Contains(l, " level=")
}

func EndErrors(s string) string {
	var useful []string
	for _, l := range strings.Split(reAnsi.ReplaceAllString(s, ""), "\n") {
		l = strings.Trim(strings.TrimSpace(l), frame)
		if isLogLine(l) {
			continue
		}
		if strings.IndexFunc(l, func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }) >= 0 {
			useful = append(useful, Summary(l, ""))
		}
	}
	switch len(useful) {
	case 0:
		return ""
	case 1:
		return useful[0]
	}
	return useful[0] + " … " + useful[len(useful)-1]
}

func ExitCode(err error) string {
	var ee *exec.ExitError
	switch {
	case err == nil:
		return "code 0"
	case errors.As(err, &ee) && ee.ExitCode() >= 0:
		return fmt.Sprintf("code %d", ee.ExitCode())
	}
	return err.Error()
}

// A cause read from the stderr end is not appended again.
func causeError(cause, code, errs string, f Facts) error {
	err := fmt.Errorf("%w (%s)", errors.New(cause), code)
	if f.CauseFromStderr {
		return err
	}
	return WithErrors(err, errs)
}

func WithErrors(err error, errs string) error {
	if f := EndErrors(errs); f != "" && !strings.Contains(err.Error(), f) {
		return fmt.Errorf("%w; stderr: %s", err, f)
	}
	return err
}

func ReadQueue(path string, max int) string {
	if path == "" {
		return ""
	}
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer func() { _ = f.Close() }()
	st, err := f.Stat()
	if err != nil {
		return ""
	}
	off := int64(0)
	if max > 0 && st.Size() > int64(max) {
		off = st.Size() - int64(max)
	}
	if _, err := f.Seek(off, 0); err != nil {
		return ""
	}
	b := make([]byte, 0, 1024)
	buf := make([]byte, 32<<10)
	for {
		n, err := f.Read(buf)
		b = append(b, buf[:n]...)
		if err != nil {
			break
		}
	}
	if max > 0 && len(b) > max {
		b = b[len(b)-max:]
	}
	return string(b)
}
