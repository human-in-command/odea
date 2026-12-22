//go:build linux

package turnspine

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"odea/connector/internal/contract"
	"odea/connector/internal/machine"
)

// leaveSleep: a real turn in a real scope, over, that left a `sleep` behind;
// returns the pid of that sleep.
func leaveSleep(t *testing.T, core *Core[*recConv], key string) int {
	t.Helper()
	dir := t.TempDir()
	pidFile := filepath.Join(dir, "pid")
	cv := &recConv{Record: Record{Key: key, Job: key, FirstDone: make(chan struct{})}}
	Retain(core, cv)
	script := "setsid sleep 300 </dev/null >/dev/null 2>&1 & echo $! > " + pidFile
	if _, err := LaunchTurn(core, cv, []string{"/bin/sh", "-c", script}, dir, os.Environ(), ""); err != nil {
		t.Fatal(err)
	}
	core.Jobs.Wait()
	b, err := os.ReadFile(pidFile)
	if err != nil {
		t.Fatal(err)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(b)))
	if err != nil || pid <= 1 {
		t.Fatalf("pid %q: %v", b, err)
	}
	t.Cleanup(func() { _ = syscall.Kill(pid, syscall.SIGKILL) })
	if len(cv.SpineScopes()) != 1 {
		t.Fatalf("scope of the finished turn not recorded: %v", cv.SpineScopes())
	}
	return pid
}

// processGone: dead, or a zombie its adoptive parent has not reaped yet.
func processGone(pid int) bool { return syscall.Kill(pid, 0) != nil || LeaderExited(pid) }

// The whole path on the user's systemd: a finished turn left a `sleep`; ending
// its session stops it, the one of the other session lives on.
func TestTerminateStopsRealScope(t *testing.T) {
	t.Setenv("ODEA_NO_SYSTEMCTL", "")
	probe := machine.OutsideService([]string{"/bin/sh"}, "odea-toolx-probe")
	if len(probe) == 1 {
		t.Skip("no user systemd here")
	}
	core := scopeCore(t, &fakeScopes{})
	core.Scopes = machine.SystemScopes()
	core.TurnsFolder = t.TempDir()
	core.Wrap = func(argv []string, _ *[]string) []string { return argv }
	stamp := strconv.FormatInt(time.Now().UnixNano(), 10)
	mine, others := leaveSleep(t, core, "k1"+stamp), leaveSleep(t, core, "k2"+stamp)

	msg, err := Terminate(core, contract.TerminateTarget{Job: "k1" + stamp, StopLeftovers: true})
	if err != nil || !strings.Contains(msg, "leftover processes stopped") {
		t.Fatalf("%q, %v", msg, err)
	}
	core.Jobs.Wait()
	if !processGone(mine) {
		t.Error("the sleep of the ended session is still alive")
	}
	if processGone(others) {
		t.Error("the sleep of the other session was stopped")
	}
}
