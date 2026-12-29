//go:build linux

package machine

import (
	"fmt"
	"os"
	"os/exec"
	"time"
)

type scopeSupport uint8

const (
	scopeUnsupported scopeSupport = iota
	scopeSliceOnly
	scopeWithOOMD
)

// Replayed before every launch (#1069): never cache a systemd-run success forever.
var probeScope = func(systemdRun string) scopeSupport {
	if runScopeProbe(systemdRun, true) {
		return scopeWithOOMD
	}
	if runScopeProbe(systemdRun, false) {
		return scopeSliceOnly
	}
	return scopeUnsupported
}

func runScopeProbe(systemdRun string, oomPressureKill bool) bool {
	unit := fmt.Sprintf("odea-sonde-%d-%d", os.Getpid(), time.Now().UnixNano())
	args := []string{"--user", "--scope", "--collect", "--quiet", "--slice=" + SessionSlice}
	if oomPressureKill {
		args = append(args, "-p", "ManagedOOMMemoryPressure=kill")
	}
	args = append(args, "--unit="+unit, "--", "true")
	cmd, end := CommandWithTimeout(10*time.Second, systemdRun, args...)
	defer end()
	cmd.Env = userSystemdEnv()
	return cmd.Run() == nil
}

// Replaced by trials (outofservice_linux_test.go).
var (
	lookPathFunc = exec.LookPath
	isDirFunc    = IsDir
)

// userRuntimeDir: the XDG_RUNTIME_DIR to add when the connector's
// environment lacks it (the user manager's bus is there) — "" when there
// is nothing to add. The probe (userSystemdEnv) and the launch (prefixEnv)
// add the same value, so both run in the same conditions (#1069).
func userRuntimeDir() string {
	if os.Getenv("XDG_RUNTIME_DIR") != "" {
		return ""
	}
	if run := fmt.Sprintf("/run/user/%d", os.Getuid()); isDirFunc(run) {
		return run
	}
	return ""
}

// userSystemdEnv: the environment, with XDG_RUNTIME_DIR if missing
// (the user manager's bus is there) — like systemctl().
func userSystemdEnv() []string {
	env := os.Environ()
	if run := userRuntimeDir(); run != "" {
		env = append(env, "XDG_RUNTIME_DIR="+run)
	}
	return env
}

// scopeAvailable: systemd-run is there, trials do not forbid systemd
// (ODEA_NO_SYSTEMCTL=1), and the probe — replayed before every launch,
// a success is never kept (#1069) — succeeded; returns its path and support level.
func scopeAvailable() (string, scopeSupport) {
	if NoSystemctl() {
		return "", scopeUnsupported
	}
	exe, err := lookPathFunc("systemd-run")
	if err != nil {
		return "", scopeUnsupported
	}
	return exe, probeScope(exe)
}

// OutsideService: `cmd` in a transient scope `unit` if user systemd allows
// it, otherwise as is. The wrapped command carries the probe's XDG_RUNTIME_DIR
// addition itself (prefixEnv): the launch runs in the same conditions as the
// probe, even when the connector's environment lacks the variable (#1069) —
// without it the probe can succeed where the launch fails.
func OutsideService(cmd []string, unit string) []string {
	if len(cmd) == 0 {
		return cmd
	}
	// A binary that cannot be found leaves as is: its error stays its own
	// (FileNotFoundError), not a systemd-run failure.
	if _, err := lookPathFunc(cmd[0]); err != nil {
		return cmd
	}
	// The probe's addition must be carryable before probing: without it the
	// launch would run in other conditions than the probe, and the probe
	// would have run for nothing.
	run := userRuntimeDir()
	envBin := ""
	if run != "" {
		var err error
		if envBin, err = lookPathFunc("env"); err != nil {
			return cmd
		}
	}
	exe, support := scopeAvailable()
	if support == scopeUnsupported {
		return cmd
	}
	out := outOfServiceCommand(exe, cmd, unit, support == scopeWithOOMD)
	if run != "" {
		out = prefixEnv(envBin, out, run)
	}
	return out
}

// prefixEnv (pure): `argv` prefixed by `envBin` and the XDG_RUNTIME_DIR
// assignment of `run`. `env` execs the command — same PID, same outputs —
// so the addition reaches systemd-run and the tool it runs, exactly like
// the probe's environment (userSystemdEnv). Callers pass a found binary and
// a non-empty `run`.
func prefixEnv(envBin string, argv []string, run string) []string {
	out := make([]string, 0, len(argv)+2)
	out = append(out, envBin, "XDG_RUNTIME_DIR="+run)
	return append(out, argv...)
}
