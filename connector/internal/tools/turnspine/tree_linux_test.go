//go:build linux

package turnspine

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestParseCgroupV2PathAndIsDedicatedTurnScope(t *testing.T) {
	t.Parallel()
	cg := "0::/user.slice/user-1000.slice/user@1000.service/app.slice/odea-opencode-1-2.scope\n"
	got := parseCgroupV2Path(cg)
	if got != "/user.slice/user-1000.slice/user@1000.service/app.slice/odea-opencode-1-2.scope" {
		t.Fatalf("parseCgroupV2Path = %q", got)
	}
	if parseCgroupV2Path("1:name=systemd:/foo\n") != "" {
		t.Fatal("expected empty for non-v2 cgroup line")
	}

	self := "/user.slice/user-1000.slice/user@1000.service/app.slice/odea.service"
	if !isDedicatedTurnScope(got, self) {
		t.Fatal("dedicated odea-*.scope must be accepted")
	}
	if isDedicatedTurnScope(got, got) {
		t.Fatal("must reject the caller's own cgroup")
	}
	if isDedicatedTurnScope("/user.slice/user-1000.slice/user@1000.service/app.slice/odea.service", "/other") {
		t.Fatal("must reject odea.service")
	}
	if isDedicatedTurnScope("/user.slice/user-1000.slice/user@1000.service", "/other") {
		t.Fatal("must reject user@1000.service")
	}
	if isDedicatedTurnScope("/", "/other") || isDedicatedTurnScope("", "/other") {
		t.Fatal("must reject root/empty cgroup")
	}
}

func TestCollectDescendantPIDs(t *testing.T) {
	t.Parallel()
	// Tree: 100 (leader, pgid 100) -> 101 (child, pgid 100) -> 102 (detached bash tool, pgid 102)
	// Unrelated: 200 (parent 1, pgid 200)
	stats := map[int]string{
		100: "100 (opencode) S 50 100 100 0 -1 0 0 0 0 0 0 0 0 20 0 1 0 1000",
		101: "101 (sh (x)) S 100 100 100 0 -1 0 0 0 0 0 0 0 0 20 0 1 0 1001",
		102: "102 (sleep) S 101 102 102 0 -1 0 0 0 0 0 0 0 0 20 0 1 0 1002",
		200: "200 (other) S 1 200 200 0 -1 0 0 0 0 0 0 0 0 20 0 1 0 1003",
	}
	pids, pgids := collectDescendantPIDs(100, func(p int) (string, error) {
		s, ok := stats[p]
		if !ok {
			return "", os.ErrNotExist
		}
		return s, nil
	}, func() []int { return []int{100, 101, 102, 200} })

	slices.Sort(pids)
	if !slices.Equal(pids, []int{101, 102}) {
		t.Fatalf("pids = %v, want [101 102]", pids)
	}
	if !slices.Equal(pgids, []int{102}) {
		t.Fatalf("pgids = %v, want [102]", pgids)
	}
}

func TestReadScopePIDs(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	sub := filepath.Join(dir, "sub")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "cgroup.procs"), []byte("111\n222\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sub, "cgroup.procs"), []byte("222\n333\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	got := readScopePIDs(dir)
	slices.Sort(got)
	if !slices.Equal(got, []int{111, 222, 333}) {
		t.Fatalf("readScopePIDs = %v, want [111 222 333]", got)
	}
}

// TestHelperTurnDetachedProcess is a subprocess helper for
// TestStopTreeAndStopPidKillDetachedChild:
//   - "leader": spawns a "detached" grandchild in a new session (setsid),
//     records its PID in ODEA_TEST_CHILD_FILE, and waits until signaled.
//   - "detached": calls setsid() and sleeps until signaled.
func TestHelperTurnDetachedProcess(t *testing.T) {
	mode := os.Getenv("ODEA_TEST_TURN_ROLE")
	if mode == "" {
		return
	}
	switch mode {
	case "leader":
		child := exec.Command(os.Args[0], "-test.run=^TestHelperTurnDetachedProcess$")
		child.Env = append(os.Environ(), "ODEA_TEST_TURN_ROLE=detached")
		child.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
		if err := child.Start(); err != nil {
			os.Exit(2)
		}
		if err := os.WriteFile(os.Getenv("ODEA_TEST_CHILD_FILE"), []byte(strconv.Itoa(child.Process.Pid)), 0o600); err != nil {
			os.Exit(3)
		}
		_ = child.Wait()
		os.Exit(0)
	case "detached":
		for {
			time.Sleep(time.Second)
		}
	}
}

func TestStopTreeKillsDetachedChild(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	childFile := filepath.Join(dir, "child.pid")

	cmd := exec.Command(os.Args[0], "-test.run=^TestHelperTurnDetachedProcess$")
	cmd.Env = append(os.Environ(),
		"ODEA_TEST_TURN_ROLE=leader",
		"ODEA_TEST_CHILD_FILE="+childFile,
	)
	Prepare(cmd)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() {
		_ = cmd.Wait()
		close(done)
	}()

	var childPID int
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if b, err := os.ReadFile(childFile); err == nil {
			if n, err := strconv.Atoi(strings.TrimSpace(string(b))); err == nil && n > 1 {
				childPID = n
				break
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	if childPID == 0 {
		_ = cmd.Process.Kill()
		<-done
		t.Fatal("detached child never wrote its PID")
	}
	defer func() {
		if childPID > 1 {
			_ = syscall.Kill(childPID, syscall.SIGKILL)
		}
	}()

	if err := StopTree(cmd, done); err != nil {
		t.Fatalf("StopTree: %v", err)
	}

	// The detached child (in its own session/PGID, outside -leaderPID) must be gone.
	aliveDeadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(aliveDeadline) {
		if syscall.Kill(childPID, 0) != nil || LeaderExited(childPID) {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("detached child pid %d survived StopTree", childPID)
}
