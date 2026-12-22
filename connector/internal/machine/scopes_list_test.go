package machine

import (
	"errors"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"odea/shared/apiv3"
)

func TestScopeSourcesList(t *testing.T) {
	files := map[string]string{
		"/sys/fs/cgroup/app/x/memory.current": "2048\n",
		"/sys/fs/cgroup/app/x/cgroup.procs":   "20\n21\n",
		"/proc/20/comm":                       "node\n",
		"/proc/20/cmdline":                    "node\x00server.js\x00",
		"/proc/20/stat":                       "20 (my node) S " + strings.Repeat("0 ", 18) + "500 0",
		"/proc/21/comm":                       "sh\n",
		"/proc/21/stat":                       "21 (sh) S " + strings.Repeat("0 ", 18) + "900 0",
	}
	now := time.Date(2026, 1, 2, 12, 0, 0, 0, time.UTC)
	var listed []string
	s := scopeSources{
		now:       func() time.Time { return now },
		monotonic: func() (time.Duration, error) { return 1000 * time.Second, nil },
		readFile: func(path string) ([]byte, error) {
			if v, ok := files[path]; ok {
				return []byte(v), nil
			}
			return nil, os.ErrNotExist
		},
		ctl: func(args ...string) (string, error) {
			if args[0] == "list-units" {
				listed = args
				return "odea-a-1.scope loaded active running x\nagora-b-2.scope loaded active running y\n", nil
			}
			if args[len(args)-1] == "agora-b-2.scope" {
				return "", errors.New("gone")
			}
			return "ControlGroup=/app/x\nActiveEnterTimestampMonotonic=400000000\n", nil
		},
	}
	got, err := s.list()
	if err != nil || len(got) != 1 {
		t.Fatalf("list = %+v, %v", got, err)
	}
	if !slices.Contains(listed, "odea-*") || !slices.Contains(listed, "agora-*") {
		t.Fatalf("both prefixes must be listed: %v", listed)
	}
	scope := got[0]
	if scope.Name != "odea-a-1" || *scope.MemoryBytes != 2048 || !scope.StartedAt.Equal(now.Add(-600*time.Second)) {
		t.Fatalf("scope = %+v", scope)
	}
	if len(scope.Processes) != 2 || scope.Processes[0].Name != "node" || scope.Processes[0].Start != 500 ||
		!slices.Equal(scope.Processes[0].Argv, []string{"node", "server.js"}) {
		t.Fatalf("processes = %+v", scope.Processes)
	}
	s.monotonic = func() (time.Duration, error) { return 0, errors.New("no clock") }
	if got, err := s.list(); err != nil || len(got) != 1 || !got[0].StartedAt.IsZero() {
		t.Fatalf("an unread clock must leave the start unknown: %+v, %v", got, err)
	}
	s.ctl = func(...string) (string, error) { return "", errors.New("no bus") }
	if _, err := s.list(); err == nil {
		t.Fatal("a failed listing must not read as no scope")
	}
}

func TestOwnerlessScopes(t *testing.T) {
	proc := func(pid int, start uint64, name string, argv ...string) ScopeProcess {
		return ScopeProcess{PID: pid, Start: start, Name: name, Argv: argv}
	}
	memory := int64(10)
	scopes := []ScopeFacts{
		{Name: "odea-recorded-1", Processes: []ScopeProcess{proc(1, 1, "a")}},
		{Name: "odea-by-pid-2", Processes: []ScopeProcess{proc(2, 1, "b")}},
		{Name: "odea-shared-3", Processes: []ScopeProcess{proc(4, 9, "child"), proc(3, 5, "svc", "svc", "--secret-flag")}},
		{Name: "agora-left-4", MemoryBytes: &memory, StartedAt: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC),
			Processes: []ScopeProcess{proc(6, 8, "sh"), proc(5, 2, "node", "node", "--token=x")}},
		{Name: "odea-empty-5"},
	}
	got := OwnerlessScopes(scopes, ScopeHolders{
		Names:  []string{"odea-recorded-1.scope"},
		PIDs:   []int{2, 4}, // 4 runs inside the shared service: still shared
		Shared: []func([]string) bool{func(argv []string) bool { return len(argv) > 0 && argv[0] == "svc" }},
	})
	at := "2026-01-02T03:04:05Z"
	want := []apiv3.OwnerlessScope{
		{Name: "agora-left-4", Kind: apiv3.ScopeKindLeftover, StartedAt: &at, MemoryBytes: &memory, Processes: 2, MainProcess: "node"},
		{Name: "odea-shared-3", Kind: apiv3.ScopeKindShared, Processes: 2, MainProcess: "svc"},
	}
	if len(got) != 2 || *got[0].StartedAt != at {
		t.Fatalf("got %+v", got)
	}
	got[0].StartedAt, want[0].StartedAt = nil, nil
	if !slices.Equal(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}
