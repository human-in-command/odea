package zcode

// The engine speaks only over pipes, which cannot be reconnected: it dies when they
// close or its service group is killed (systemd KillMode=control-group), so the relay
// holds them. Without a client for patienceRelais, it shuts down with its engine.

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"odea/connector/internal/contract"
	"odea/connector/internal/machine"
)

// Atomic: tests change it while relays are alive.
func setting(d time.Duration) *atomic.Int64 {
	v := new(atomic.Int64)
	v.Store(int64(d))
	return v
}

var (
	maxBuffer    = setting(64 << 20)
	maxPatience  = setting(24 * time.Hour)
	patienceStep = setting(30 * time.Second)
	cutTimeout   = setting(3 * time.Second)
)

// Only the tail is kept: the connector reads it (Client.LastError).
const (
	maxErrors  = 256 << 10
	keptErrors = errSize
)

func RelayMain(m contract.Machine, argv []string) int {
	o, engine, err := readRelayArgs(argv)
	if err != nil {
		fmt.Fprintln(os.Stderr, "zcode relay:", err)
		return 2
	}
	r, err := setRelay(m, o, engine)
	if err != nil {
		fmt.Fprintln(os.Stderr, "zcode relay:", err)
		return 1
	}
	return r.hold()
}

type relayOptions struct {
	socket, errs, journal string
	// Written to the engine as soon as it starts: the relay delivers the prompt itself,
	// so a turn still runs when the connector that started it dies at once.
	firstLine string
}

func readRelayArgs(argv []string) (relayOptions, []string, error) {
	var o relayOptions
	var engine []string
	for i := 0; i < len(argv); i++ {
		switch argv[i] {
		case "--socket", "--erreurs", "--journal", "--first-line":
			if i+1 >= len(argv) {
				return o, nil, errors.New(argv[i] + ": missing path")
			}
			i++
			switch argv[i-1] {
			case "--socket":
				o.socket = argv[i]
			case "--erreurs":
				o.errs = argv[i]
			case "--journal":
				o.journal = argv[i]
			case "--first-line":
				o.firstLine = argv[i]
			}
		case "--":
			engine = argv[i+1:]
			i = len(argv)
		default:
			return o, nil, errors.New("unknown argument: " + argv[i])
		}
	}
	if o.socket == "" || o.errs == "" || len(engine) == 0 {
		return o, nil, errors.New(`requires --socket, --erreurs and engine argv after "--"`)
	}
	if o.journal == "" {
		o.journal = strings.TrimSuffix(o.errs, ".err") + ".relais.log"
	}
	return o, engine, nil
}

type relay struct {
	m      contract.Machine
	o      relayOptions
	engine []string

	proc  *exec.Cmd
	stdin io.WriteCloser
	pid   int
	start string

	ln      net.Listener
	signals chan os.Signal
	exited  chan struct{}

	mu         sync.Mutex
	buffer     []byte
	client     net.Conn
	lastClient time.Time

	muE       sync.Mutex
	muJournal sync.Mutex
}

func setRelay(m contract.Machine, o relayOptions, engine []string) (*relay, error) {
	if err := os.MkdirAll(filepath.Dir(o.socket), 0o700); err != nil {
		return nil, err
	}
	_ = os.Remove(o.socket)
	ln, err := net.Listen("unix", o.socket)
	if err != nil {
		return nil, err
	}
	if !m.ACLProtection() { // On Windows the directory's ACL applies, as for odea.sock.
		if err := os.Chmod(o.socket, 0o600); err != nil {
			_ = ln.Close()
			return nil, err
		}
	}
	errF, err := os.OpenFile(o.errs, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		_ = ln.Close()
		return nil, err
	}
	r := &relay{m: m, o: o, engine: engine, lastClient: time.Now()}
	cmd := exec.Command(engine[0], engine[1:]...)
	newGroup(cmd)
	cmd.Env = machine.StripServerSecrets(os.Environ())
	cmd.Stderr = &boundedWriter{f: errF}
	if r.stdin, err = cmd.StdinPipe(); err != nil {
		_ = ln.Close()
		return nil, err
	}
	output, err := cmd.StdoutPipe()
	if err != nil {
		_ = ln.Close()
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		_ = ln.Close()
		return nil, err
	}
	r.proc, r.pid, r.ln = cmd, cmd.Process.Pid, ln
	if o.firstLine != "" {
		r.writeFirstLine(o.firstLine)
	}
	r.start, _ = m.ProcessStart(r.pid)
	if r.start == "" {
		r.noteDown("unreadable engine start time (pid %d): adoption will treat it as dead", r.pid)
	}
	r.signals = make(chan os.Signal, 1)
	signal.Notify(r.signals, syscall.SIGTERM, os.Interrupt)
	r.exited = make(chan struct{})
	go func() {
		r.pump(output)
		close(r.exited)
	}()
	go func() { _ = cmd.Wait() }()
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go r.serve(conn)
		}
	}()
	return r, nil
}

// On failure the engine idles and the connector, which sees no event, ends the turn.
func (r *relay) writeFirstLine(path string) {
	b, err := os.ReadFile(path)
	if err != nil {
		r.noteDown("first line unreadable (%v)", err)
		return
	}
	if len(b) == 0 || b[len(b)-1] != '\n' {
		b = append(b, '\n')
	}
	r.muE.Lock()
	defer r.muE.Unlock()
	if _, err := r.stdin.Write(b); err != nil {
		r.noteDown("first line not written (%v)", err)
	}
}

func (r *relay) hold() int {
	tick := time.NewTicker(time.Duration(patienceStep.Load()))
	defer tick.Stop()
	for {
		select {
		case <-r.exited:
			r.noteDown("engine exited (pid %d): relay shutting down", r.pid)
			r.closeSocket()
			return 0
		case s := <-r.signals:
			r.noteDown("signal %s: stopping engine (pid %d)", s, r.pid)
			r.cutEngine()
			r.closeSocket()
			return 0
		case <-tick.C:
			r.mu.Lock()
			last := r.lastClient
			r.mu.Unlock()
			if patience := time.Duration(maxPatience.Load()); time.Since(last) > patience {
				r.noteDown("no connector for %s: shutting down (timeout reached)", patience)
				r.cutEngine()
				r.closeSocket()
				return 0
			}
		}
	}
}

func (r *relay) closeSocket() {
	if r.ln != nil {
		_ = r.ln.Close()
	}
	_ = os.Remove(r.o.socket)
}

// Pipe first, then the group: children may outlive their parent.
func (r *relay) cutEngine() {
	if r.stdin != nil {
		_ = r.stdin.Close()
	}
	if v, _ := r.m.ProcessAlive(r.pid, r.start); !v {
		return
	}
	<-time.After(time.Duration(cutTimeout.Load()))
	if v, _ := r.m.ProcessAlive(r.pid, r.start); v {
		killGroupOf(r.pid)
	}
}

// Chunks, not lines: a stream without newlines would otherwise slip past the bound.
func (r *relay) pump(f io.Reader) {
	b := make([]byte, 32*1024)
	for {
		n, err := f.Read(b)
		if n > 0 {
			if !r.deliver(b[:n]) {
				return
			}
		}
		if err != nil {
			return
		}
	}
}

func (r *relay) deliver(chunk []byte) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.client != nil {
		if _, err := r.client.Write(chunk); err == nil {
			return true
		}
		_ = r.client.Close()
		r.client = nil
	}
	if int64(len(r.buffer))+int64(len(chunk)) > maxBuffer.Load() {
		r.noteDown("buffer full (%d B without connector): stopping engine — turn lost",
			len(r.buffer)+len(chunk))
		go r.cutEngine()
		return false
	}
	r.buffer = append(r.buffer, chunk...)
	return true
}

func (r *relay) serve(conn net.Conn) {
	b, _ := json.Marshal(relayBanner{Relay: 1,
		processIdentity: selfIdentity(r.m),
		Engine:          processIdentity{PID: r.pid, Start: r.start}})
	r.mu.Lock()
	old := r.client
	_, err := conn.Write(append(b, '\n'))
	if err == nil && len(r.buffer) > 0 {
		_, err = conn.Write(r.buffer)
	}
	if err != nil {
		_ = conn.Close()
		r.mu.Unlock()
		return
	}
	r.buffer = nil
	r.client = conn
	r.lastClient = time.Now()
	r.mu.Unlock()
	if old != nil {
		_ = old.Close()
	}
	buf := make([]byte, 32*1024)
	for {
		n, err := conn.Read(buf)
		if n > 0 {
			r.muE.Lock()
			_, werr := r.stdin.Write(buf[:n])
			r.muE.Unlock()
			if werr != nil {
				_ = conn.Close()
				return
			}
		}
		if err != nil {
			_ = conn.Close()
			r.mu.Lock()
			if r.client == conn {
				r.client = nil
			}
			r.mu.Unlock()
			return
		}
	}
}

func selfIdentity(m contract.Machine) processIdentity {
	d, _ := m.ProcessStart(os.Getpid())
	return processIdentity{PID: os.Getpid(), Start: d}
}

// muJournal is a leaf lock: noter may be called with r.mu held.
func (r *relay) noteDown(format string, a ...any) {
	l := time.Now().Format("2006-01-02 15:04:05") + " " + fmt.Sprintf(format, a...)
	r.muJournal.Lock()
	defer r.muJournal.Unlock()
	if f, err := os.OpenFile(r.o.journal, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600); err == nil {
		_, _ = io.WriteString(f, l+"\n")
		_ = f.Close()
	}
}

type boundedWriter struct {
	f    *os.File
	size int64
}

func (e *boundedWriter) Write(p []byte) (int, error) {
	n, err := e.f.Write(p)
	e.size += int64(n)
	if err == nil && e.size > maxErrors {
		_ = e.shrink() // Errors writing the log are ignored: they must not kill the engine.
	}
	return n, err
}

func (e *boundedWriter) shrink() error {
	if _, err := e.f.Seek(-keptErrors, io.SeekEnd); err != nil {
		return err
	}
	queue, err := io.ReadAll(io.LimitReader(e.f, keptErrors))
	if err != nil {
		return err
	}
	if err := e.f.Truncate(0); err != nil {
		return err
	}
	if _, err := e.f.Seek(0, io.SeekStart); err != nil {
		return err
	}
	_, err = e.f.Write(queue)
	e.size = int64(len(queue))
	return err
}

// Unix socket paths are capped near 108 characters: a sha256 prefix keeps it short.
func shortHash(folder string) string {
	s := sha256.Sum256([]byte(folder))
	return hex.EncodeToString(s[:])[:16]
}
