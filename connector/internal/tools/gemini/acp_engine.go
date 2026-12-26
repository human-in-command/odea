package gemini

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"odea/connector/internal/state"
)

// -- real start (detached relay on Linux, otherwise direct pipes) -------------------------

var acpRelaySeq atomic.Uint64

func shortACPHash(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:])[:16]
}

func (a *Agent) acpEnginePaths(key string) (socket, errs, journal string, err error) {
	d := a.acpEnginesFolder()
	if err := os.MkdirAll(d, 0o700); err != nil {
		return "", "", "", err
	}
	// #2549: per-instance nonce prevents a dying relay's closeSocket() from
	// removing a newly started relay's socket.
	nonce := strconv.FormatInt(time.Now().UnixNano(), 36) + "-" + strconv.FormatUint(acpRelaySeq.Add(1), 36)
	base := filepath.Join(d, shortACPHash(key)+"-"+nonce)
	return base + ".sock", base + ".err", base + ".relais.log", nil
}

func (a *Agent) acpEnginesFolder() string {
	if a.enginesFolder != "" {
		return a.enginesFolder
	}
	return filepath.Join(state.For(a.home, runtime.GOOS).State, "gemini-moteurs")
}

func (a *Agent) trackPendingRelayFiles(paths []string, add bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if add {
		if a.pendingRelayFiles == nil {
			a.pendingRelayFiles = map[string]int{}
		}
		for _, p := range paths {
			if p != "" {
				a.pendingRelayFiles[p]++
			}
		}
		return
	}
	for _, p := range paths {
		if p == "" {
			continue
		}
		if n := a.pendingRelayFiles[p]; n <= 1 {
			delete(a.pendingRelayFiles, p)
		} else {
			a.pendingRelayFiles[p] = n - 1
		}
	}
}

func (a *Agent) untrackRelayFiles(rel *persistedACPRelay) {
	if rel == nil {
		return
	}
	var paths []string
	if rel.Socket != "" {
		paths = append(paths, rel.Socket)
	}
	if rel.Errors != "" {
		paths = append(paths, rel.Errors, strings.TrimSuffix(rel.Errors, ".err")+".relais.log")
	}
	a.trackPendingRelayFiles(paths, false)
}

func removeRelayFiles(socket, errs, relayJournal string) {
	if socket != "" {
		_ = os.Remove(socket)
		if errs == "" {
			base := strings.TrimSuffix(socket, ".sock")
			_ = os.Remove(base + ".err")
			_ = os.Remove(base + ".relais.log")
		}
	}
	if errs != "" {
		_ = os.Remove(errs)
		_ = os.Remove(strings.TrimSuffix(errs, ".err") + ".relais.log")
	}
	if relayJournal != "" {
		_ = os.Remove(relayJournal)
	}
}

// cleanOrphanEngineFiles removes leftover .sock/.err/.relais.log files in
// gemini-moteurs that no active or starting relay owns (#2549).
func (a *Agent) cleanOrphanEngineFiles() {
	d := a.acpEnginesFolder()
	entries, err := os.ReadDir(d)
	if err != nil {
		return
	}
	keep := map[string]bool{}
	a.mu.Lock()
	for p, n := range a.pendingRelayFiles {
		if n > 0 {
			keep[p] = true
		}
	}
	for _, c := range a.convs {
		if c == nil || c.Terminated || c.ACPRelay == nil {
			continue
		}
		rel := c.ACPRelay
		if rel.Socket != "" {
			keep[rel.Socket] = true
		}
		if rel.Errors != "" {
			keep[rel.Errors] = true
			keep[strings.TrimSuffix(rel.Errors, ".err")+".relais.log"] = true
		}
	}
	a.mu.Unlock()
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		if !strings.HasSuffix(name, ".err") && !strings.HasSuffix(name, ".relais.log") && !strings.HasSuffix(name, ".sock") {
			continue
		}
		full := filepath.Join(d, name)
		if !keep[full] {
			_ = os.Remove(full)
		}
	}
}

// startRealACP: starts an `agy acp` server — through a detached relay outside
// the service's cgroup on Linux when possible (it survives restarts of the
// connector), otherwise through direct pipes in its own process group.
func (a *Agent) startRealACP(cfg acpConfig) (acpEngine, *persistedACPRelay, error) {
	argv, err := ACPCommand(cfg.Binary, cfg.Args)
	if err != nil {
		return nil, nil, err
	}
	m, rel, errR := a.startRelayACP(cfg, argv)
	if errR == nil {
		return m, rel, nil
	}
	a.journal("conversation %s: acp relay failed (%v), falling back to direct pipes", cfg.Key, errR)
	m, err = startDirectACP(cfg, argv)
	return m, nil, err
}

func (a *Agent) startRelayACP(cfg acpConfig, engineArgv []string) (acpEngine, *persistedACPRelay, error) {
	if a.goos != "linux" || a.offService == nil || a.machine == nil {
		return nil, nil, errors.New("acp relay unavailable")
	}
	self, err := os.Executable()
	if err != nil || self == "" {
		return nil, nil, errors.New("executable not found")
	}
	socket, errs, relayJournal, err := a.acpEnginePaths(cfg.Key)
	if err != nil {
		return nil, nil, err
	}
	paths := []string{socket, errs, relayJournal}
	a.trackPendingRelayFiles(paths, true)
	fail := func(err error) (acpEngine, *persistedACPRelay, error) {
		removeRelayFiles(socket, errs, relayJournal)
		a.trackPendingRelayFiles(paths, false)
		return nil, nil, err
	}

	relayArgv := []string{self, "__relais-gemini", "--socket", socket, "--erreurs", errs,
		"--journal", relayJournal, "--"}
	relayArgv = append(relayArgv, engineArgv...)
	unit := "odea-gemini-acp-" + strings.TrimSuffix(filepath.Base(socket), ".sock")
	cmdArgv := a.offService(relayArgv, unit)
	if len(cmdArgv) == 0 || cmdArgv[0] == relayArgv[0] {
		return fail(errors.New("systemd scope unavailable"))
	}
	cmd := exec.Command(cmdArgv[0], cmdArgv[1:]...)
	cmd.Dir, cmd.Env = cfg.Folder, cfg.Env
	prepareTree(cmd)
	if err := cmd.Start(); err != nil {
		return fail(err)
	}
	go func() { _ = cmd.Wait() }()

	end := time.Now().Add(acpSocketTimeout)
	for {
		if _, err := os.Stat(socket); err == nil {
			break
		}
		if time.Now().After(end) {
			_ = stopPid(cmd.Process.Pid)
			return fail(errors.New("gemini relay socket did not appear"))
		}
		time.Sleep(acpSocketStep)
	}
	var banner acpRelayBanner
	var cli *acpClient
	cli, banner, err = a.plugACPSocket(cfg, socket, errs)
	if err != nil {
		_ = stopPid(cmd.Process.Pid)
		return fail(err)
	}
	rel := &persistedACPRelay{
		SystemdUnit: unit,
		Socket:      socket,
		Errors:      errs,
		PID:         banner.PID,
		Start:       banner.Start,
		EnginePID:   banner.Engine.PID,
		EngineStart: banner.Engine.Start,
	}
	cli.shut = func() { a.cutACPRelay(rel) }
	return cli, rel, nil
}

func (a *Agent) plugACPSocket(cfg acpConfig, socket, errs string) (*acpClient, acpRelayBanner, error) {
	conn, err := net.DialTimeout("unix", socket, 5*time.Second)
	if err != nil {
		return nil, acpRelayBanner{}, err
	}
	if err := conn.SetReadDeadline(time.Now().Add(5 * time.Second)); err != nil {
		_ = conn.Close()
		return nil, acpRelayBanner{}, err
	}
	reader := bufio.NewReader(conn)
	line, err := reader.ReadBytes('\n')
	if err != nil {
		_ = conn.Close()
		return nil, acpRelayBanner{}, fmt.Errorf("missing relay banner: %w", err)
	}
	var b acpRelayBanner
	if json.Unmarshal(line, &b) != nil || b.Relay != 1 {
		_ = conn.Close()
		return nil, acpRelayBanner{}, fmt.Errorf("unreadable relay banner")
	}
	if err := conn.SetReadDeadline(time.Time{}); err != nil {
		_ = conn.Close()
		return nil, acpRelayBanner{}, err
	}
	cli := newACPClientFromStream(reader, conn, cfg, true, errs, nil, true)
	return cli, b, nil
}

func (a *Agent) cutACPRelay(rel *persistedACPRelay) {
	a.cutACPRelayWith(rel, stopPid, stopRelayProcess)
}

func (a *Agent) cutACPRelayWith(rel *persistedACPRelay, stopEngine func(int) error, stopRelay func(int, func() bool)) {
	if rel == nil {
		return
	}
	// #2549: stop the engine while it is still alive so turnspine.StopPid can
	// capture PTY setsid() descendants and the scope cgroup before the relay exits.
	if rel.EnginePID > 0 && (rel.EngineStart == "" || a.alive(rel.EnginePID, rel.EngineStart)) {
		_ = stopEngine(rel.EnginePID)
	}
	if rel.PID > 0 && (rel.Start == "" || a.alive(rel.PID, rel.Start)) {
		stopRelay(rel.PID, func() bool {
			return rel.Start != "" && a.alive(rel.PID, rel.Start)
		})
	}
	removeRelayFiles(rel.Socket, rel.Errors, "")
	a.untrackRelayFiles(rel)
}

func startDirectACP(cfg acpConfig, argv []string) (acpEngine, error) {
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Dir, cmd.Env = cfg.Folder, cfg.Env
	prepareTree(cmd)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		_ = stdin.Close()
		return nil, err
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		_ = stdin.Close()
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	procFinished := make(chan struct{})
	reader := bufio.NewReader(stdout)
	cli := newACPClientFromStream(reader, stdin, cfg, false, "", nil, false)
	if cmd.Process != nil {
		cli.enginePID = cmd.Process.Pid
	}
	cli.shut = func() {
		_ = stopTree(cmd, procFinished)
	}
	errEnd := make(chan struct{})
	go func() {
		cli.keepError(stderr)
		close(errEnd)
	}()
	cli.launchReading(reader, func() {
		<-errEnd
		_ = cmd.Wait()
		close(procFinished)
		if cmd.Process != nil {
			_ = stopPid(cmd.Process.Pid)
		}
	})
	return cli, nil
}
