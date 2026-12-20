//go:build linux

package turnspine

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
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
