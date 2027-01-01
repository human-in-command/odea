package pi

// The relay holds Pi's pipes, so a turn outlives a connector restart; the connector plugs back into its socket.
// The turn ends on Pi's `agent_settled`: the connector then asks Pi to shut down (SIGTERM).

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"

	"odea/connector/internal/tools/turnspine"
)

type relayBanner struct {
	Relay  int    `json:"relais"`
	PID    int    `json:"pid"`
	Start  string `json:"debut"`
	Engine struct {
		PID   int    `json:"pid"`
		Start string `json:"debut"`
	} `json:"moteur"`
}

var (
	relaySocketWait = 10 * time.Second
	relaySocketStep = 50 * time.Millisecond
)

type relayTurn struct {
	a      *Agent
	banner relayBanner
	socket string
	out    string
	errs   string

	mu      sync.Mutex
	conn    net.Conn
	settled bool
	hands   *turnspine.HandBook
	done    chan struct{}
}

func (t *relayTurn) Finished() <-chan struct{} { return t.done }
func (t *relayTurn) Active() bool              { return !turnspine.Done(t) }
func (t *relayTurn) Fingerprint() (int, string, string) {
	return t.banner.PID, t.out, t.errs
}

func (t *relayTurn) Result() (string, error) {
	<-t.done
	b, _ := os.ReadFile(t.out)
	return string(b), nil
}

func (t *relayTurn) Errors() string {
	b, _ := os.ReadFile(t.errs)
	return string(b)
}

func (t *relayTurn) Stop() error {
	if t.banner.Engine.PID > 0 {
		_ = turnspine.StopPid(t.banner.Engine.PID)
	}
	if t.banner.PID > 0 {
		_ = turnspine.StopPid(t.banner.PID)
	}
	select {
	case <-t.done:
	case <-time.After(5 * time.Second):
	}
	return nil
}

// Without `--socket` (Windows, the former mode) the engine runs as a plain process on files.
func (a *Agent) launchTurnFile(argv []string, folder string, env []string, input, output, errs string) (turnspine.Turn, error) {
	if !isRelayLaunch(argv) {
		return turnspine.StartOnFiles(argv, folder, env, input, output, errs)
	}
	argv, socket := fillRelayPaths(argv, errs)
	if f, err := os.OpenFile(output, os.O_WRONLY|os.O_CREATE|os.O_TRUNC|os.O_APPEND, 0o600); err != nil {
		return nil, err
	} else {
		_ = f.Close()
	}
	_ = os.Remove(socket)
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Dir, cmd.Env = folder, env
	turnspine.Prepare(cmd)
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	go func() { _ = cmd.Wait() }()
	t, err := a.plugTurn(socket, output, errs)
	if err != nil {
		_ = turnspine.StopPid(cmd.Process.Pid)
		return nil, err
	}
	return t, nil
}

func (a *Agent) plugTurn(socket, output, errs string) (*relayTurn, error) {
	return a.plugTurnRestoring(socket, output, errs, "", turnspine.Hands{})
}

// Hands steered but not yet seen are expected back in the events of a turn found again after a restart.
func (a *Agent) plugTurnRestoring(socket, output, errs, key string, hands turnspine.Hands) (*relayTurn, error) {
	if a.dial != nil {
		conn, err := a.dial(socket)
		if err != nil {
			return nil, err
		}
		return a.plugConn(conn, socket, output, errs, key, hands)
	}
	end := time.Now().Add(relaySocketWait)
	for {
		if _, err := os.Stat(socket); err == nil {
			break
		}
		if time.Now().After(end) {
			return nil, errors.New("pi relay socket did not appear")
		}
		time.Sleep(relaySocketStep)
	}
	conn, err := net.DialTimeout("unix", socket, 5*time.Second)
	if err != nil {
		return nil, err
	}
	return a.plugConn(conn, socket, output, errs, key, hands)
}

func (a *Agent) plugConn(conn net.Conn, socket, output, errs, key string, hands turnspine.Hands) (*relayTurn, error) {
	_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	r := bufio.NewReaderSize(conn, 1<<20)
	line, err := r.ReadBytes('\n')
	var b relayBanner
	if err != nil || json.Unmarshal(line, &b) != nil || b.Relay != 1 {
		_ = conn.Close()
		return nil, fmt.Errorf("unreadable pi relay banner")
	}
	_ = conn.SetReadDeadline(time.Time{})
	t := &relayTurn{a: a, banner: b, socket: socket, out: output, errs: errs, conn: conn,
		hands: turnspine.NewHandBook(), done: make(chan struct{})}
	t.hands.Restore(key, hands)
	a.registerTurn(t)
	go t.pump(r)
	return t, nil
}

func (t *relayTurn) pump(r *bufio.Reader) {
	defer func() {
		t.mu.Lock()
		_ = t.conn.Close()
		t.mu.Unlock()
		turnspine.FinishSteers(&t.a.Core, t.hands, t)
		t.a.forgetTurn(t)
		close(t.done)
	}()
	f, err := os.OpenFile(t.out, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o600)
	if err != nil {
		return
	}
	defer func() { _ = f.Close() }()
	for {
		line, err := r.ReadString('\n')
		if line != "" {
			_, _ = f.WriteString(t.a.MaskHeldCredentials(line))
			t.seen(strings.TrimRight(line, "\r\n"))
		}
		if err != nil {
			return
		}
	}
}

func (t *relayTurn) seen(line string) {
	if userMessageLine(line) {
		for _, h := range turnspine.MarkersIn(line) {
			turnspine.ConfirmHand(&t.a.Core, t.hands, h.Hand)
		}
	}
	if settledLine(line) || promptRejected(line) {
		t.mu.Lock()
		first := !t.settled
		t.settled = true
		t.mu.Unlock()
		if first && t.banner.Engine.PID > 0 {
			_ = t.a.shutdownEngine(t.banner.Engine.PID)
		}
	}
}

func (t *relayTurn) send(line string) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.settled || t.conn == nil {
		return false
	}
	_ = t.conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
	_, err := t.conn.Write([]byte(line + "\n"))
	return err == nil
}

func (t *relayTurn) takesInput() bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return !t.settled
}

func (t *relayTurn) Send(hand, text string) bool { return t.send(steerLine(hand, text)) }

func (t *relayTurn) Markers() []turnspine.HandSeen {
	b, _ := os.ReadFile(t.out)
	return markersIn(string(b))
}
