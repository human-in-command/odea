package zcode

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"runtime"
	"time"
)

// Starts the engine (filtered environment, own group) and its reading loop.
// The execution key may be absent here: it is read on each callback.
func Start(cfg SentinelConfig) (*Client, error) {
	if cfg.Binary == "" || cfg.Folder == "" || cfg.Builtin == "" || cfg.Personal == "" {
		return nil, errors.New("sentinel: binary, folder, builtin and home required")
	}
	if cfg.CallTimeout == 0 {
		cfg.CallTimeout = 60 * time.Second
	}
	if cfg.Journal == nil {
		cfg.Journal = func(string) {}
	}
	c := &Client{cfg: cfg, calls: map[string]chan rpcEnvelope{},
		evWake: make(chan struct{}, 1), done: make(chan struct{})}
	// The embedded app (ZCode.exe, /opt/ZCode/zcode) takes its CLI script as its
	// first argument.
	argv := cliLine(cfg.Binary, scriptCLI(cfg.Binary), runtime.GOOS)
	var args []string
	args = append(args, argv[1:]...)
	args = append(args, "app-server", "--stdio", "--surface", "desktop")
	c.proc = exec.Command(argv[0], args...)
	c.proc.Dir = cfg.Folder
	c.proc.Env = LaunchEnv(os.Environ(), map[string]string{
		"ZCODE_BUILTIN_PROVIDER_CONFIG_FILE":  cfg.Builtin,
		"ZCODE_PERSONAL_PROVIDER_CONFIG_FILE": cfg.Personal,
	}, "")
	var err error
	if c.stdin, err = c.proc.StdinPipe(); err != nil {
		return nil, err
	}
	output, err := c.proc.StdoutPipe()
	if err != nil {
		return nil, err
	}
	errPipe, err := c.proc.StderrPipe()
	if err != nil {
		return nil, err
	}
	// Own process group: the engine and its children stop together, never a zombie.
	newGroup(c.proc)
	if err := c.proc.Start(); err != nil {
		return nil, err
	}
	c.pid = c.proc.Process.Pid
	c.kill = c.killGroup
	// Wait closes the pipes: it runs only once the reads are done, or the last lines
	// (the last event, the 429) are lost. The GROUP is killed when the engine exits, always.
	endOutput, endError := make(chan struct{}), make(chan struct{})
	go func() { c.read(bufio.NewReader(output)); close(endOutput) }()
	go func() { c.keepError(errPipe); close(endError) }()
	c.waitOutput(endOutput, endError)
	return c, nil
}

// In relay mode there is NO cut here: a cut would kill the engine a new connector has
// just re-adopted (on Windows the new version starts before the old one exits).
// Only Close, a deliberate action, cuts a relay.
func (c *Client) waitOutput(endOutput, endError chan struct{}) {
	go func() {
		<-endOutput
		<-endError
		if c.proc != nil {
			_ = c.proc.Wait()
		}
		if c.kill != nil && !c.relay {
			c.kill()
		}
		close(c.done)
	}()
}

// Designated by pid AND start time: a pid alone is reused.
type processIdentity struct {
	PID   int    `json:"pid"`
	Start string `json:"debut"`
}

// The relay's first line to each client: the relay's and its engine's identity.
// The connector checks them against its registry and the machine (triple agreement).
type relayBanner struct {
	Relay int `json:"relais"`
	processIdentity
	Engine processIdentity `json:"moteur"`
}

// Reaches a detached relay's socket: banner first, then the JSON-RPC stream as is.
// cut stops the relay and its engine; it runs when the client closes.
func Plug(cfg SentinelConfig, address string, cut func()) (*Client, relayBanner, error) {
	conn, err := net.DialTimeout("unix", address, 5*time.Second)
	if err != nil {
		return nil, relayBanner{}, fmt.Errorf("relay: %w", err)
	}
	if err := conn.SetReadDeadline(time.Now().Add(5 * time.Second)); err != nil {
		_ = conn.Close()
		return nil, relayBanner{}, err
	}
	l := bufio.NewReader(conn)
	line, err := l.ReadBytes('\n')
	if err != nil {
		_ = conn.Close()
		return nil, relayBanner{}, fmt.Errorf("relay: missing banner: %w", err)
	}
	var b relayBanner
	if json.Unmarshal(line, &b) != nil || b.Relay != 1 {
		_ = conn.Close()
		return nil, relayBanner{}, fmt.Errorf("relay: unreadable banner: %s", line)
	}
	if err := conn.SetReadDeadline(time.Time{}); err != nil {
		_ = conn.Close()
		return nil, relayBanner{}, err
	}
	if cfg.CallTimeout == 0 {
		cfg.CallTimeout = 60 * time.Second
	}
	if cfg.Journal == nil {
		cfg.Journal = func(string) {}
	}
	c := &Client{cfg: cfg, stdin: conn, calls: map[string]chan rpcEnvelope{},
		evWake: make(chan struct{}, 1), done: make(chan struct{}),
		relay: true, kill: cut, errFile: cfg.ErrorsFile, pid: b.Engine.PID}
	endOutput, endError := make(chan struct{}), make(chan struct{})
	go func() { c.read(l); close(endOutput) }()
	close(endError)
	c.waitOutput(endOutput, endError)
	return c, b, nil
}
