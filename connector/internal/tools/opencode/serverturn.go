package opencode

// Attached to a per-turn server, `opencode run` takes messages while it runs: a message
// posted during a turn is seen after the tool in flight (OpenCode 1 via prompt_async,
// OpenCode 2 via /api/session/<id>/prompt). So the turn is a detached helper,
// `odea __relais-opencode`, with a per-turn password.
// A server that does not start leaves the turn as `opencode run` alone; a connector
// restart does not touch the turn: it finds the server in the file.

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"regexp"
	"strings"
	"sync"
	"syscall"
	"time"

	"odea/connector/internal/machine"
	"odea/connector/internal/tools/opencode/driver"
	"odea/connector/internal/tools/turnspine"
)

// Placeholders of the helper's command, filled when the turn starts: the paths are
// not known before.
const (
	phServerFile   = "{server-file}"
	phPasswordFile = "{password-file}"
	phOut          = "{turn-out}"
	relayCommand   = "__relais-opencode"
	serverUser     = "opencode"
	passwordEnv    = "OPENCODE_SERVER_PASSWORD"
	userEnv        = "OPENCODE_SERVER_USERNAME"
	serverReady    = 20 * time.Second
	serverStopWait = 3 * time.Second
	drainQuiet     = 1500 * time.Millisecond
	drainMax       = 45 * time.Second
	finalLimit     = 200
	maxLimit       = 3200
	drainErrors    = 5
	recoverTries   = 10
	recoverPause   = 200 * time.Millisecond
)

type serverFile struct {
	URL string `json:"url"`
	PID int    `json:"pid"`
}

func relayWrap(self string, runCmd []string) []string {
	return relayWrapMajor(self, "1", runCmd)
}

func relayWrapMajor(self, major string, runCmd []string) []string {
	if major == "" {
		major = "1"
	}
	argv := []string{self, relayCommand, "--major", major, "--bin", runCmd[0], "--server-file", phServerFile,
		"--password-file", phPasswordFile, "--out", phOut, "--"}
	return append(argv, runCmd[1:]...)
}

func isServerLaunch(argv []string) bool {
	for _, a := range argv {
		if a == relayCommand {
			return true
		}
	}
	return false
}

func turnFiles(errs string) (serverPath, passwordPath string) {
	base := strings.TrimSuffix(errs, ".err")
	return base + ".server", base + ".password"
}

func fillServerPaths(argv []string, errs, out string) []string {
	server, password := turnFiles(errs)
	res := make([]string, len(argv))
	for i, a := range argv {
		switch a {
		case phServerFile:
			a = server
		case phPasswordFile:
			a = password
		case phOut:
			a = out
		}
		res[i] = a
	}
	return res
}

func attachArgs(runArgs []string, url string) []string {
	return driverByMajor("1").AttachArgs(runArgs, url)
}

type helperOptions struct {
	major, bin, serverFile, passwordFile, out string
	hc                                        *http.Client
	quiet                                     time.Duration
}

func readHelperArgs(argv []string) (helperOptions, []string, error) {
	o := helperOptions{major: "1"}
	var run []string
	for i := 0; i < len(argv); i++ {
		switch argv[i] {
		case "--major", "--bin", "--server-file", "--password-file", "--out":
			if i+1 >= len(argv) {
				return o, nil, errors.New(argv[i] + ": missing value")
			}
			i++
			switch argv[i-1] {
			case "--major":
				o.major = argv[i]
			case "--bin":
				o.bin = argv[i]
			case "--server-file":
				o.serverFile = argv[i]
			case "--password-file":
				o.passwordFile = argv[i]
			case "--out":
				o.out = argv[i]
			}
		case "--":
			run = argv[i+1:]
			i = len(argv)
		default:
			return o, nil, errors.New("unknown argument: " + argv[i])
		}
	}
	if o.bin == "" || len(run) == 0 || run[0] != "run" {
		return o, nil, errors.New(`requires --bin and "-- run …"`)
	}
	return o, run, nil
}

func relayedRun(bin string, run []string) *exec.Cmd {
	cmd := exec.Command(bin, run...)
	cmd.Stdin = os.Stdin
	return cmd
}

// The password comes from the environment, never an argument.
func ServerTurnMain(argv []string) int {
	o, run, err := readHelperArgs(argv)
	if err != nil {
		fmt.Fprintln(os.Stderr, "opencode relay:", err)
		return 2
	}
	drv := driverByMajor(o.major)
	// Signals are taken from the very start: a turn stopped while its server comes up
	// leaves nothing behind.
	stop := make(chan struct{})
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	var runCmd atomicCmd
	done := make(chan struct{})
	defer close(done)
	go func() {
		first := true
		for {
			select {
			case s := <-sig:
				if first {
					close(stop)
					first = false
				}
				if c := runCmd.get(); c != nil {
					_ = c.Process.Signal(s) // every signal is passed on, not only the first
				}
			case <-done:
				return
			}
		}
	}()
	defer signal.Stop(sig)

	pw := os.Getenv(passwordEnv)
	secrets := relayMaskedSecrets(pw)
	var srv *serverProc
	url := ""
	if pw != "" && o.serverFile != "" {
		srv, url = startServer(o, drv, pw, secrets, stop)
	}
	select {
	case <-stop:
		stopServer(srv, o)
		return 143
	default:
	}
	if srv != nil {
		run = drv.AttachArgs(run, url)
	}
	cmd := relayedRun(o.bin, run)
	stdout, stderr := maskedWriter(os.Stdout, secrets...), maskedWriter(os.Stderr, secrets...)
	cmd.Stdout, cmd.Stderr, cmd.Env = stdout, stderr, machine.StripServerSecrets(os.Environ())
	cmd.WaitDelay = turnspine.OutputsWait // a grandchild holding the pipes does not hold the helper
	if err := cmd.Start(); err != nil {
		fmt.Fprintln(os.Stderr, "opencode relay: run did not start:", err)
		stopServer(srv, o)
		return 1
	}
	runCmd.set(cmd)
	// A signal received between the `stop` test above and this point is not passed to the
	// run: the group kill of a terminate covers it.
	waitErr := cmd.Wait()
	_ = stdout.Close()
	_ = stderr.Close()
	if srv != nil {
		finishServerWithSecrets(o, drv, url, pw, secrets, waitErr != nil, stop)
	}
	stopServer(srv, o)
	if waitErr == nil {
		return 0
	}
	var ee *exec.ExitError
	if errors.As(waitErr, &ee) {
		return ee.ExitCode()
	}
	return 1
}

type atomicCmd struct {
	mu sync.Mutex
	c  *exec.Cmd
}

func (a *atomicCmd) set(c *exec.Cmd) { a.mu.Lock(); a.c = c; a.mu.Unlock() }
func (a *atomicCmd) get() *exec.Cmd  { a.mu.Lock(); defer a.mu.Unlock(); return a.c }

// The line `opencode serve` prints when it listens (1.x and 2.x).
var listenLine = regexp.MustCompile(`listening on (http://127\.0\.0\.1:[0-9]+)`)

// The server picks its own port (it says which). Before anything is sent it is
// proved ours: 401 without the turn's password, 200 with it.
func startServer(o helperOptions, drv driver.Driver, pw string, secrets []string, stop <-chan struct{}) (*serverProc, string) {
	cmd := exec.Command(o.bin, drv.ServeArgs()...)
	logs := maskedWriter(os.Stderr, secrets...) // the server's own log never shows secrets
	cmd.Stderr, cmd.Env = logs, append(machine.StripServerSecrets(os.Environ()), userEnv+"="+serverUser)
	// Output goes through a pipe the command copies into: Wait returns only once every
	// line is written (a StdoutPipe reader can lose the last).
	out, outW := io.Pipe()
	cmd.Stdout = outW
	cmd.WaitDelay = turnspine.OutputsWait
	if err := cmd.Start(); err != nil {
		_ = outW.Close()
		_ = logs.Close()
		fmt.Fprintln(os.Stderr, "opencode relay: server did not start:", err)
		return nil, ""
	}
	found := make(chan string, 1)
	go func() {
		sc := bufio.NewScanner(out)
		for sc.Scan() {
			line := sc.Text()
			_, _ = io.WriteString(logs, line+"\n")
			if m := listenLine.FindStringSubmatch(line); m != nil {
				select {
				case found <- m[1]:
				default:
				}
			}
		}
	}()
	proc := &serverProc{cmd: cmd, outW: outW, logs: logs}
	fail := func(why string) (*serverProc, string) {
		fmt.Fprintln(os.Stderr, "opencode relay:", why)
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		proc.closeOutputs()
		return nil, ""
	}
	var url string
	select {
	case url = <-found:
	case <-stop:
		return fail("stopped while the server came up")
	case <-time.After(serverReady):
		return fail("server not ready, the turn runs without it")
	}
	if !ownServer(&http.Client{Timeout: 5 * time.Second}, drv, url, pw) {
		return fail("the answering server is not this turn's own, the turn runs without it")
	}
	b, _ := json.Marshal(serverFile{URL: url, PID: cmd.Process.Pid})
	if writeFileAtomic(o.serverFile, b) != nil {
		return fail("server file not written")
	}
	return proc, url
}

type serverProc struct {
	cmd  *exec.Cmd
	outW io.Closer
	logs io.Closer
}

func (s *serverProc) closeOutputs() {
	_ = s.outW.Close()
	_ = s.logs.Close()
}

// Nothing else is sent to a server before it proves it knows this turn's password.
func ownServer(hc *http.Client, drv driver.Driver, url, pw string) bool {
	if drv == nil {
		drv = driverByMajor("1")
	}
	probe := func(auth bool) int {
		req, err := http.NewRequest(http.MethodGet, url+drv.ServerProbePath(), nil)
		if err != nil {
			return 0
		}
		if auth {
			req.SetBasicAuth(serverUser, pw)
		}
		resp, err := hc.Do(req)
		if err != nil {
			return 0
		}
		_ = resp.Body.Close()
		return resp.StatusCode
	}
	return probe(false) == http.StatusUnauthorized && probe(true) == http.StatusOK
}

// The turn is closed first, so no message is handed to it; then what the server still answers is waited for: a message posted in the last instant is answered, not killed with the server.
// A failed run leaves nothing to wait for. The verdict is read from the output, never the run's exit code.
func finishServer(o helperOptions, url, pw string, runFailed bool, stop <-chan struct{}) {
	finishServerWithSecrets(o, driverByMajor(o.major), url, pw, relayMaskedSecrets(pw), runFailed, stop)
}

func drainServerMessages(opts helperOptions, drv driver.Driver, client *http.Client, url, password, sid string, res Result, secrets []string, runFailed bool, stop <-chan struct{}) ([]sessionMessage, error, bool) {
	var msgs []sessionMessage
	var err error
	end := time.Now().Add(drainMax)
	waitSendsLanded(opts.serverFile, opts.quiet, stop) // posts in flight at the closing land before we look
	failures := 0
	for {
		msgs, err = fetchSince(client, drv, url, password, sid, firstSent(opts.serverFile))
		if err == nil && (runFailed || drv.Settled(msgs, ownHand)) {
			return msgs, err, false
		}
		if err != nil {
			failures++
		} else {
			failures = 0
		}
		if runFailed || errors.Is(err, errTruncated) || failures >= drainErrors || time.Now().After(end) {
			return msgs, err, false
		}
		select {
		case <-stop:
			appendRecoveredText(opts.out, sid, res, secrets, msgs, err)
			return msgs, err, true
		case <-time.After(time.Second):
		}
	}
}

func finishServerWithSecrets(opts helperOptions, drv driver.Driver, url, password string, secrets []string, runFailed bool, stop <-chan struct{}) {
	if drv == nil {
		drv = driverByMajor(opts.major)
	}
	if opts.serverFile != "" {
		_ = os.WriteFile(turnClosedPath(opts.serverFile), []byte("closed"), 0o600)
	}
	client := opts.hc
	if client == nil {
		client = &http.Client{Timeout: 5 * time.Second}
	}
	var res Result
	if data, err := os.ReadFile(opts.out); err == nil {
		res = ParseOutputWith(drv, string(data))
	}
	// No message posted to the turn: nothing to wait for, and no server read unless
	// the stream missed the turn's text.
	if !anySend(opts.serverFile) {
		text := ""
		if res.Session != "" && res.Steps > 0 && res.Text == "" && res.ErrMessage == "" {
			text = maskSecret(recoveredText(opts, drv, client, url, password, res.Session, stop), secrets...)
		}
		appendAnswered(opts.out, drv, res.Session, nil, text)
		return
	}
	sid := res.Session
	if sid == "" {
		return
	}
	msgs, err, stopped := drainServerMessages(opts, drv, client, url, password, sid, res, secrets, runFailed, stop)
	if stopped {
		return
	}
	if err != nil || (!runFailed && !drv.Settled(msgs, ownHand)) {
		// No complete record: the hands stay held, neither acknowledged nor given back,
		// since the model may have received them. The text read back is still saved.
		appendRecoveredText(opts.out, sid, res, secrets, msgs, err)
		return
	}
	text := ""
	if res.Text == "" && res.ErrMessage == "" && completedAnswer(msgs) {
		text = maskSecret(lastAssistantText(msgs), secrets...)
	}
	appendAnswered(opts.out, drv, sid, msgs, text)
}

func recoveredText(o helperOptions, drv driver.Driver, hc *http.Client, url, pw, sid string, stop <-chan struct{}) string {
	pause := o.quiet
	if pause <= 0 {
		pause = recoverPause
	}
	for i := 0; i < recoverTries; i++ {
		if msgs, _, err := fetchMessages(hc, drv, url, pw, sid, pollLimit); err == nil && completedAnswer(msgs) {
			return lastAssistantText(msgs)
		}
		if i+1 == recoverTries {
			break
		}
		select {
		case <-stop:
			return ""
		case <-time.After(pause):
		}
	}
	return ""
}

// Written without the record's closing line, so the hands stay held: the text is
// saved, nothing is decided from it.
func appendRecoveredText(out, sid string, r Result, secrets []string, msgs []sessionMessage, err error) {
	if err != nil || r.Text != "" || r.ErrMessage != "" || !completedAnswer(msgs) {
		return
	}
	text := maskSecret(lastAssistantText(msgs), secrets...)
	if text == "" {
		return
	}
	f, err := os.OpenFile(out, os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return
	}
	defer func() { _ = f.Close() }()
	_, _ = f.WriteString(odeaTextLine(sid, text) + "\n")
}

func appendAnswered(out string, drv driver.Driver, sid string, msgs []sessionMessage, text string) {
	f, err := os.OpenFile(out, os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return
	}
	defer func() { _ = f.Close() }()
	w := bufio.NewWriter(f)
	for _, line := range enteredLinesWith(drv, sid, msgs) {
		_, _ = w.WriteString(line + "\n")
	}
	if text != "" {
		_, _ = w.WriteString(odeaTextLine(sid, text) + "\n")
	}
	_, _ = w.WriteString(`{"type":"odea_entered_done"}` + "\n")
	_ = w.Flush()
}

func serveArgs() []string {
	return driverByMajor("1").ServeArgs()
}

func writeFileAtomic(path string, b []byte) error {
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func stopServer(srv *serverProc, o helperOptions) {
	if srv != nil {
		_ = srv.cmd.Process.Signal(syscall.SIGTERM)
		done := make(chan struct{})
		go func() { _ = srv.cmd.Wait(); close(done) }()
		select {
		case <-done:
		case <-time.After(serverStopWait):
			_ = srv.cmd.Process.Kill()
			<-done
		}
		srv.closeOutputs()
	}
	if o.serverFile != "" {
		_ = os.Remove(o.serverFile)
		_ = os.Remove(turnClosedPath(o.serverFile))
		removeSendMarkers(o.serverFile)
	}
	if o.passwordFile != "" {
		_ = os.Remove(o.passwordFile)
	}
}

func removeServerFiles(errs string) {
	if errs == "" {
		return
	}
	serverPath, passwordPath := turnFiles(errs)
	_ = os.Remove(serverPath)
	_ = os.Remove(passwordPath)
	_ = os.Remove(turnClosedPath(serverPath))
	removeSendMarkers(serverPath)
}

func turnClosedPath(serverPath string) string {
	return strings.TrimSuffix(serverPath, ".server") + ".closed"
}

func readServer(errs string) (url, pw string, ok bool) {
	serverPath, passwordPath := turnFiles(errs)
	b, err := os.ReadFile(serverPath)
	if err != nil {
		return "", "", false
	}
	var sf serverFile
	if json.Unmarshal(b, &sf) != nil || !strings.HasPrefix(sf.URL, "http://127.0.0.1:") {
		return "", "", false
	}
	p, err := os.ReadFile(passwordPath)
	if err != nil || strings.TrimSpace(string(p)) == "" {
		return "", "", false
	}
	return sf.URL, strings.TrimSpace(string(p)), true
}
