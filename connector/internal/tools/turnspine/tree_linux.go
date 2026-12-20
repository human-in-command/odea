//go:build linux

package turnspine

// Linux extras for StopTree and StopPid: in addition to the leader's process
// group (-pid), capture the turn's dedicated systemd scope cgroup (when
// OutsideService isolated it under an odea-*.scope unit) and any live /proc
// descendants (which may have moved to another PGID via setsid/setpgid, e.g.
// OpenCode's bash tool) before signaling the leader, so nothing survives.

import (
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"

	"odea/connector/internal/machine"
)

type turnTargets struct {
	scopeDir string
	pids     []int
	pgids    []int
}

func captureTurnTargets(pid int) turnTargets {
	var t turnTargets
	if pid <= 0 {
		return t
	}
	if cg, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/cgroup"); err == nil {
		if selfCg, err := os.ReadFile("/proc/self/cgroup"); err == nil {
			targetPath := parseCgroupV2Path(string(cg))
			selfPath := parseCgroupV2Path(string(selfCg))
			if isDedicatedTurnScope(targetPath, selfPath) {
				t.scopeDir = filepath.Join("/sys/fs/cgroup", filepath.FromSlash(strings.TrimPrefix(targetPath, "/")))
				t.pids = append(t.pids, readScopePIDs(t.scopeDir)...)
			}
		}
	}
	descPIDs, descPGIDs := collectDescendantPIDs(pid, readProcStat, listProcPIDs)
	t.pids = uniqueInts(append(t.pids, descPIDs...))
	t.pgids = uniqueInts(descPGIDs)
	return t
}

func (t turnTargets) signalAll(sig syscall.Signal, leaderPID int) {
	selfPID := os.Getpid()
	selfPGID := syscall.Getpgrp()
	pids := t.pids
	if t.scopeDir != "" {
		pids = uniqueInts(append(append([]int(nil), pids...), readScopePIDs(t.scopeDir)...))
	}
	for _, pgid := range t.pgids {
		if pgid > 1 && pgid != leaderPID && pgid != selfPGID && pgid != selfPID {
			_ = syscall.Kill(-pgid, sig)
		}
	}
	for _, p := range pids {
		if p > 1 && p != leaderPID && p != selfPID {
			_ = syscall.Kill(p, sig)
		}
	}
}

func (t turnTargets) anyAlive(leaderPID int) bool {
	selfPID := os.Getpid()
	pids := t.pids
	if t.scopeDir != "" {
		pids = uniqueInts(append(append([]int(nil), pids...), readScopePIDs(t.scopeDir)...))
	}
	for _, p := range pids {
		if p <= 1 || p == leaderPID || p == selfPID {
			continue
		}
		if !LeaderExited(p) && syscall.Kill(p, 0) == nil {
			return true
		}
	}
	return false
}

// parseCgroupV2Path extracts the unified cgroup v2 path from /proc/<pid>/cgroup.
func parseCgroupV2Path(content string) string {
	for _, line := range strings.Split(content, "\n") {
		if strings.HasPrefix(line, "0::") {
			return strings.TrimSpace(strings.TrimPrefix(line, "0::"))
		}
	}
	return ""
}

// isDedicatedTurnScope reports whether targetPath is a transient Odea scope
// cgroup distinct from the connector's own cgroup (never killing odea.service
// or the caller's session cgroup).
func isDedicatedTurnScope(targetPath, selfPath string) bool {
	if targetPath == "" || targetPath == "/" || targetPath == selfPath {
		return false
	}
	base := path.Base(targetPath)
	return strings.HasPrefix(base, "odea-") && strings.HasSuffix(base, ".scope")
}

func readScopePIDs(scopeDir string) []int {
	if scopeDir == "" {
		return nil
	}
	var out []int
	_ = filepath.WalkDir(scopeDir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || d.Name() != "cgroup.procs" {
			return nil
		}
		if b, err := os.ReadFile(p); err == nil {
			out = append(out, parseProcPIDs(string(b))...)
		}
		return nil
	})
	return uniqueInts(out)
}

func parseProcPIDs(content string) []int {
	var out []int
	for _, f := range strings.Fields(content) {
		if n, err := strconv.Atoi(f); err == nil && n > 1 {
			out = append(out, n)
		}
	}
	return out
}

func readProcStat(pid int) (string, error) {
	b, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
	if err != nil {
		return "", err
	}
	return string(b), nil
}

func listProcPIDs() []int {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return nil
	}
	out := make([]int, 0, len(entries))
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		if n, err := strconv.Atoi(e.Name()); err == nil && n > 1 {
			out = append(out, n)
		}
	}
	return out
}

// collectDescendantPIDs walks /proc stats and returns all descendant PIDs of
// rootPID along with their process group IDs.
func collectDescendantPIDs(rootPID int, statOf func(int) (string, error), allPIDs func() []int) (pids []int, pgids []int) {
	if rootPID <= 1 {
		return nil, nil
	}
	children := map[int][]int{}
	pgrp := map[int]int{}
	for _, p := range allPIDs() {
		line, err := statOf(p)
		if err != nil {
			continue
		}
		_, fields, err := machine.StatFields(line)
		if err != nil || len(fields) < 3 {
			continue
		}
		ppid, err1 := strconv.Atoi(fields[1])
		pgid, err2 := strconv.Atoi(fields[2])
		if err1 != nil || ppid <= 0 {
			continue
		}
		children[ppid] = append(children[ppid], p)
		if err2 == nil && pgid > 1 {
			pgrp[p] = pgid
		}
	}
	seen := map[int]bool{rootPID: true}
	queue := []int{rootPID}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		for _, ch := range children[cur] {
			if seen[ch] {
				continue
			}
			seen[ch] = true
			pids = append(pids, ch)
			if g := pgrp[ch]; g > 1 && g != rootPID {
				pgids = append(pgids, g)
			}
			queue = append(queue, ch)
		}
	}
	return pids, uniqueInts(pgids)
}

func uniqueInts(in []int) []int {
	if len(in) == 0 {
		return nil
	}
	seen := make(map[int]bool, len(in))
	out := make([]int, 0, len(in))
	for _, v := range in {
		if v > 0 && !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	return out
}
