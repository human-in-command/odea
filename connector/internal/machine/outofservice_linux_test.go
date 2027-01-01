//go:build linux

package machine

import (
	"fmt"
	"os"
	"reflect"
	"testing"
)

type probeTrial struct {
	calls int
	envs  [][]string
}

func trialProbe(t *testing.T, answers []scopeSupport) (*probeTrial, string) {
	t.Helper()
	t.Setenv("XDG_RUNTIME_DIR", "")
	t.Setenv("ODEA_NO_SYSTEMCTL", "")
	origLookPath, origIsDir, origProbe := lookPathFunc, isDirFunc, probeScope
	t.Cleanup(func() { lookPathFunc, isDirFunc, probeScope = origLookPath, origIsDir, origProbe })
	lookPathFunc = func(name string) (string, error) {
		switch name {
		case "systemd-run":
			return "/usr/bin/systemd-run", nil
		case "env":
			return "/usr/bin/env", nil
		case "vibe":
			return "/usr/bin/vibe", nil
		}
		return "", fmt.Errorf("not found: %s", name)
	}
	isDirFunc = func(string) bool { return true }
	tr := &probeTrial{}
	probeScope = func(string) scopeSupport {
		tr.envs = append(tr.envs, userSystemdEnv())
		a := answers[tr.calls]
		tr.calls++
		return a
	}
	return tr, fmt.Sprintf("/run/user/%d", os.Getuid())
}

func containsEnv(env []string, kv string) bool {
	for _, e := range env {
		if e == kv {
			return true
		}
	}
	return false
}

// #1069: the probe and the launch receive the same XDG_RUNTIME_DIR value.
func TestOutsideServiceSameXdgRuntimeDirAsProbe(t *testing.T) {
	tr, run := trialProbe(t, []scopeSupport{scopeWithOOMD, scopeWithOOMD})
	tool := []string{"vibe", "--prompt"}

	got := OutsideService(tool, "odea-vibe-test-a")
	want := []string{"/usr/bin/env", "XDG_RUNTIME_DIR=" + run, "/usr/bin/systemd-run",
		"--user", "--scope", "--collect", "--quiet",
		"--slice=odea-sessions.slice", "-p", "ManagedOOMMemoryPressure=kill",
		"--unit=odea-vibe-test-a", "--description=odea-vibe-test-a", "--", "vibe", "--prompt"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("launch without XDG_RUNTIME_DIR:\n got %q\nwant %q", got, want)
	}
	if tr.calls != 1 {
		t.Fatalf("probe calls: %d, want 1", tr.calls)
	}
	if !containsEnv(tr.envs[0], "XDG_RUNTIME_DIR="+run) {
		t.Errorf("probe environment carries no XDG_RUNTIME_DIR=%s while the launch prefix does: %q", run, tr.envs[0])
	}

	t.Setenv("XDG_RUNTIME_DIR", "/custom/run")
	got = OutsideService(tool, "odea-vibe-test-b")
	want = []string{"/usr/bin/systemd-run", "--user", "--scope", "--collect", "--quiet",
		"--slice=odea-sessions.slice", "-p", "ManagedOOMMemoryPressure=kill",
		"--unit=odea-vibe-test-b", "--description=odea-vibe-test-b", "--", "vibe", "--prompt"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("launch with XDG_RUNTIME_DIR:\n got %q\nwant %q", got, want)
	}
	if !containsEnv(tr.envs[1], "XDG_RUNTIME_DIR=/custom/run") {
		t.Errorf("probe environment does not inherit XDG_RUNTIME_DIR=/custom/run: %q", tr.envs[1])
	}
}

func TestOutsideServiceFallbackWithoutOOMProperty(t *testing.T) {
	trial, run := trialProbe(t, []scopeSupport{scopeSliceOnly})
	tool := []string{"vibe", "--prompt"}

	got := OutsideService(tool, "odea-vibe-test-fallback")
	want := []string{"/usr/bin/env", "XDG_RUNTIME_DIR=" + run, "/usr/bin/systemd-run",
		"--user", "--scope", "--collect", "--quiet",
		"--slice=odea-sessions.slice",
		"--unit=odea-vibe-test-fallback", "--description=odea-vibe-test-fallback", "--", "vibe", "--prompt"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("fallback without OOM property:\n got %q\nwant %q", got, want)
	}
	if trial.calls != 1 {
		t.Fatalf("probe calls: %d, want 1", trial.calls)
	}
}

func TestOutsideServiceEnvLookupBeforeProbe(t *testing.T) {
	tr, _ := trialProbe(t, []scopeSupport{scopeWithOOMD})
	lookPathFunc = func(name string) (string, error) {
		switch name {
		case "systemd-run":
			return "/usr/bin/systemd-run", nil
		case "vibe":
			return "/usr/bin/vibe", nil
		}
		return "", fmt.Errorf("not found: %s", name)
	}
	tool := []string{"vibe", "--prompt"}
	if got := OutsideService(tool, "odea-vibe-test-c"); !reflect.DeepEqual(got, tool) {
		t.Errorf("no env binary: got %q, want the command as is %q", got, tool)
	}
	if tr.calls != 0 {
		t.Errorf("probe ran %d times although the addition cannot be carried", tr.calls)
	}
}

func TestOutsideServiceReprobesBeforeEveryLaunch(t *testing.T) {
	tr, _ := trialProbe(t, []scopeSupport{scopeWithOOMD, scopeUnsupported, scopeSliceOnly})
	tool := []string{"vibe", "--prompt"}

	if got := OutsideService(tool, "odea-vibe-test-1"); len(got) == len(tool) {
		t.Errorf("probe succeeded: want the wrapped command, got %q", got)
	}
	if tr.calls != 1 {
		t.Fatalf("probe calls: %d, want 1", tr.calls)
	}

	if got := OutsideService(tool, "odea-vibe-test-2"); !reflect.DeepEqual(got, tool) {
		t.Errorf("failing systemd-run: got %q, want the command as is %q", got, tool)
	}
	if tr.calls != 2 {
		t.Errorf("probe calls: %d, want 2 (replayed before the next launch)", tr.calls)
	}

	if got := OutsideService(tool, "odea-vibe-test-3"); len(got) == len(tool) {
		t.Errorf("probe succeeded again: want the wrapped command, got %q", got)
	}
	if tr.calls != 3 {
		t.Errorf("probe calls: %d, want 3", tr.calls)
	}
}

func TestPrefixEnv(t *testing.T) {
	argv := []string{"/usr/bin/systemd-run", "--user", "--scope", "--", "vibe", "--prompt"}
	got := prefixEnv("/usr/bin/env", argv, "/run/user/1000")
	want := []string{"/usr/bin/env", "XDG_RUNTIME_DIR=/run/user/1000", "/usr/bin/systemd-run",
		"--user", "--scope", "--", "vibe", "--prompt"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
	if argv[0] != "/usr/bin/systemd-run" || len(argv) != 6 {
		t.Errorf("input slice mutated: %q", argv)
	}
}
