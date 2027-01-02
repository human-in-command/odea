package zcode

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"sync/atomic"
	"time"

	"odea/connector/internal/machine"
)

func computerBuiltin() string {
	if builtin := os.Getenv("ZCODE_BUILTIN_PROVIDER_CONFIG_FILE"); builtin != "" {
		return builtin
	}
	return defaultBuiltin()
}

func computerPersonal() string {
	if personal := os.Getenv("ZCODE_PERSONAL_PROVIDER_CONFIG_FILE"); personal != "" {
		return personal
	}
	if home, err := os.UserHomeDir(); err == nil {
		return filepath.Join(home, ".zcode", "v2", "provider_config.json")
	}
	return ""
}

// No detached relay here: the engine starts inside the service, as before.
var errNoRelay = errors.New("no relay here")

// Through its detached relay when the machine can take it out of the service group: it survives a restart of the connector,
// which re-adopts it. Otherwise direct pipes (macOS, fallback).
func (z *ZCode) startEngine(cfg SentinelConfig, folder string) (EngineHold, error) {
	if c, err := z.setEngineRelay(cfg, folder); err == nil {
		return c, nil
	} else if !errors.Is(err, errNoRelay) {
		z.journal("engine for %s: relay failed (%v) — running engine in service as before", folder, err)
	}
	return Start(cfg)
}

// enginePaths: the socket and files of a directory's relay, under the state —
// directory at 0700, short names (shortHash: the address of a Unix socket holds in
// ~108 characters), never the readable path.
func (z *ZCode) enginePaths(folder string) (socket, errs, journal string, err error) {
	d := filepath.Join(z.stateDir, enginesFolder)
	if err := os.MkdirAll(d, 0o700); err != nil {
		return "", "", "", err
	}
	base := filepath.Join(d, shortHash(folder))
	return base + ".sock", base + ".err", base + ".relais.log", nil
}

// Outside the service (Linux: systemd scope; Windows: detached), the engine survives a restart of the connector:
// without it, the engine dies with the pipes that the restart cuts. The identity (pid + start) tells a live relay from a recycled pid.
func (z *ZCode) setEngineRelay(cfg SentinelConfig, folder string) (*Client, error) {
	system := z.machine.Name()
	if z.holding.offService == nil || (system != "linux" && system != "windows") {
		return nil, errNoRelay
	}
	self, err := os.Executable()
	if err != nil || self == "" {
		return nil, errNoRelay
	}
	socket, errs, relayJournal, err := z.enginePaths(folder)
	if err != nil {
		return nil, err
	}
	engine := append(cliLine(cfg.Binary, scriptCLI(cfg.Binary), system), "app-server", "--stdio", "--surface", "desktop")
	argv := []string{self, "__relais-zcode", "--socket", socket, "--erreurs", errs,
		"--journal", relayJournal, "--"}
	argv = append(argv, engine...)
	// A UNIQUE unit name per relay: a former fixed name was refused by systemd while an orphan left by a session kept the
	// old scope open for days. Windows: no scope; the exit is played on the creation flags (startRelay).
	unit, cmdArgv := "", argv
	if system == "linux" {
		unit = relayUnit(folder)
		cmdArgv = z.holding.offService(argv, unit)
		if len(cmdArgv) == 0 || cmdArgv[0] == argv[0] {
			return nil, errNoRelay // no scope: the relay would die with the service
		}
	}
	env := LaunchEnv(os.Environ(), map[string]string{
		"ZCODE_BUILTIN_PROVIDER_CONFIG_FILE":  cfg.Builtin,
		"ZCODE_PERSONAL_PROVIDER_CONFIG_FILE": cfg.Personal,
	}, "")
	cmd, err := startRelay(func() *exec.Cmd {
		c := exec.Command(cmdArgv[0], cmdArgv[1:]...)
		c.Dir, c.Env = cfg.Folder, env
		return c
	})
	if err != nil {
		return nil, err
	}
	go func() { _ = cmd.Wait() }()
	pid := cmd.Process.Pid
	start, err := z.machine.ProcessStart(pid)
	if err != nil || start == "" {
		return nil, fmt.Errorf("relay started (pid %d): unreadable start time %w", pid, err)
	}
	if err := waitPath(socket, engineSocketTimeout); err != nil {
		return nil, fmt.Errorf("relay exited (pid %d): %w", pid, err)
	}
	cut := func() { z.cutRelay(folder, pid, start) }
	cfg.ErrorsFile = errs
	c, banner, err := Plug(cfg, socket, cut)
	if err != nil {
		cut()
		return nil, err
	}
	// the relay says who it is: it must be the one just started
	if banner.PID != pid || banner.Start != start {
		c.Close()
		return nil, fmt.Errorf("socket %s belongs to another relay (pid %d, expected %d)", socket, banner.PID, pid)
	}
	z.noteEngine(&persistedEngine{Folder: folder, Socket: socket, Errors: errs,
		Journal: relayJournal, SystemdUnit: unit, PID: pid, Start: start})
	z.journal("engine for %s detached (relay %d, engine %d) — will survive restart", folder, pid, banner.Engine.PID)
	return c, nil
}

// Identified by pid AND start (never a recycled pid). Linux: SIGTERM (the relay cuts its engine cleanly), then SIGKILL.
// Windows, where machine.Stop refuses: the whole tree through `taskkill /T /F` (killGroupOf), identity checked before.
func (z *ZCode) cutRelay(folder string, pid int, start string) {
	if z.machine.Name() != "windows" {
		if _, err := machine.Stop(z.machine, pid, start, time.Duration(cutTimeout.Load())); err != nil {
			z.journal("engine relay for %s (pid %d): cannot stop (%v)", folder, pid, err)
		}
		return
	}
	if pid <= 1 || start == "" {
		z.journal("engine relay for %s (pid %d): cannot stop (unknown identity)", folder, pid)
		return
	}
	if v, err := z.machine.ProcessAlive(pid, start); err != nil || !v {
		return
	}
	killGroupOf(pid)
}

var relayUnitCounter int64

func relayUnit(folder string) string {
	n := atomic.AddInt64(&relayUnitCounter, 1)
	return machine.UnitName(scopePrefix + shortHash(folder) + "-" +
		strconv.FormatInt(time.Now().UnixNano(), 36) + "-" +
		strconv.FormatInt(n, 36))
}

// Any kind of path counts: a Unix socket is not a regular file.
func waitPath(path string, timeout time.Duration) error {
	end := time.Now().Add(timeout)
	for {
		if _, err := os.Lstat(path); err == nil { // Lstat: on Windows, an AF_UNIX socket is a reparse point
			return nil
		}
		if !time.Now().Before(end) {
			return fmt.Errorf("%s missing after %s", path, timeout)
		}
		time.Sleep(50 * time.Millisecond)
	}
}
