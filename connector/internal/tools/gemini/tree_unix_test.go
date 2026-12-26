//go:build linux

package gemini

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// TestStopPidKillsSetsidHUPResistantChild verifies that stopPid stops a child
// spawned via setsid() in its own PGID=SID=PID that ignores SIGHUP (#2549).
func TestStopPidKillsSetsidHUPResistantChild(t *testing.T) {
	dir := t.TempDir()
	pidFile := filepath.Join(dir, "child.pid")
	script := `trap '' HUP; setsid /bin/sh -c 'trap "" HUP; echo $$ > "$1"; exec sleep 300' _ "` + pidFile + `" </dev/null >/dev/null 2>&1 & wait`
	cmd := exec.Command("/bin/sh", "-c", script)
	prepareTree(cmd)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() {
		_ = cmd.Wait()
		close(done)
	}()
	t.Cleanup(func() {
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	})

	var childPID int
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if b, err := os.ReadFile(pidFile); err == nil {
			if n, err := strconv.Atoi(strings.TrimSpace(string(b))); err == nil && n > 1 {
				childPID = n
				break
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	if childPID <= 1 {
		t.Fatal("setsid child pid was not written")
	}
	t.Cleanup(func() { _ = syscall.Kill(childPID, syscall.SIGKILL) })

	pgid, err := syscall.Getpgid(childPID)
	if err != nil || pgid == cmd.Process.Pid {
		t.Fatalf("expected child in its own PGID != parent %d, got pgid=%d err=%v", cmd.Process.Pid, pgid, err)
	}

	if err := stopPid(cmd.Process.Pid); err != nil {
		t.Fatal(err)
	}
	<-done

	if syscall.Kill(childPID, 0) == nil {
		// Wait briefly for kernel reap if zombie, then check state.
		if stat, err := os.ReadFile("/proc/" + strconv.Itoa(childPID) + "/stat"); err == nil && !strings.Contains(string(stat), ") Z ") {
			t.Fatalf("setsid HUP-resistant child %d survived stopPid", childPID)
		}
	}
}
