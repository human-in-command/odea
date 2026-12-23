package machine

// The scopes of the product that are running, and which of them no living
// session owns. Reading only: nothing here stops anything.

import (
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"odea/shared/apiv3"
)

// scopePatterns: the units listed, under the current prefix and the one used
// before the product was renamed.
var scopePatterns = []string{"odea-*", "agora-*"}

// ScopeProcess: one process of a scope. Argv is read to recognize a shared
// service; it never leaves the machine.
type ScopeProcess struct {
	PID   int
	Start uint64 // start time, in clock ticks since boot
	Name  string // /proc/<pid>/comm
	Argv  []string
}

// ScopeFacts: what one running scope holds. A zero StartedAt and a nil
// MemoryBytes mean "not read".
type ScopeFacts struct {
	Name        string
	StartedAt   time.Time
	MemoryBytes *int64
	Processes   []ScopeProcess
}

// ScopeHolders: what the living sessions of every tool hold, and how each tool
// recognizes its shared service.
type ScopeHolders struct {
	Names  []string
	PIDs   []int
	Shared []func(argv []string) bool
}

// OwnerlessScopes (pure): the scopes no living session owns. A recorded name
// wins; then a shared service, even when sessions run inside it; then the
// process of a living session. An empty scope is about to vanish: not listed.
func OwnerlessScopes(scopes []ScopeFacts, held ScopeHolders) []apiv3.OwnerlessScope {
	names := map[string]bool{}
	for _, n := range held.Names {
		names[strings.TrimSuffix(n, ".scope")] = true
	}
	out := []apiv3.OwnerlessScope{}
	for _, s := range scopes {
		if names[s.Name] || len(s.Processes) == 0 {
			continue
		}
		kind := apiv3.ScopeKindLeftover
		switch {
		case holdsShared(s, held.Shared):
			kind = apiv3.ScopeKindShared
		case slices.ContainsFunc(s.Processes, func(p ScopeProcess) bool { return slices.Contains(held.PIDs, p.PID) }):
			continue
		}
		out = append(out, ownerlessScope(s, kind))
	}
	slices.SortFunc(out, func(a, b apiv3.OwnerlessScope) int { return strings.Compare(a.Name, b.Name) })
	return out
}

func holdsShared(s ScopeFacts, shared []func([]string) bool) bool {
	return slices.ContainsFunc(s.Processes, func(p ScopeProcess) bool {
		return slices.ContainsFunc(shared, func(is func([]string) bool) bool { return is(p.Argv) })
	})
}

// ownerlessScope: the main process is the oldest one.
func ownerlessScope(s ScopeFacts, kind apiv3.ScopeKind) apiv3.OwnerlessScope {
	main := slices.MinFunc(s.Processes, func(a, b ScopeProcess) int {
		if a.Start != b.Start {
			if a.Start < b.Start {
				return -1
			}
			return 1
		}
		return a.PID - b.PID
	})
	out := apiv3.OwnerlessScope{
		Name: s.Name, Kind: kind, MemoryBytes: s.MemoryBytes,
		Processes: len(s.Processes), MainProcess: main.Name,
	}
	if !s.StartedAt.IsZero() {
		at := s.StartedAt.UTC().Format(time.RFC3339)
		out.StartedAt = &at
	}
	return out
}

// scopeSources: what the listing asks of the system, injected in tests.
type scopeSources struct {
	ctl      func(args ...string) (string, error)
	readFile func(path string) ([]byte, error)
	now      func() time.Time
	// monotonic reads CLOCK_MONOTONIC, the clock systemd stamps activations on:
	// it stops during sleep, so /proc/uptime would age a scope by every sleep.
	monotonic func() (time.Duration, error)
}

// list reads the active scopes of the product. An error means "unreadable",
// never "none".
func (s scopeSources) list() ([]ScopeFacts, error) {
	output, err := s.ctl(append([]string{"list-units", "--type=scope", "--state=active", "--no-legend", "--plain", "--no-pager"},
		scopePatterns...)...)
	if err != nil {
		return nil, err
	}
	var out []ScopeFacts
	for _, l := range strings.Split(output, "\n") {
		f := strings.Fields(l)
		if len(f) == 0 || !strings.HasSuffix(f[0], ".scope") {
			continue
		}
		detail, err := s.ctl("show", "-p", "ControlGroup", "-p", "ActiveEnterTimestampMonotonic", f[0])
		if err != nil {
			continue // gone since the list
		}
		out = append(out, s.facts(strings.TrimSuffix(f[0], ".scope"), detail))
	}
	return out, nil
}

func (s scopeSources) facts(name, detail string) ScopeFacts {
	out := ScopeFacts{Name: name}
	group := ""
	for _, l := range strings.Split(detail, "\n") {
		key, value, _ := strings.Cut(strings.TrimSpace(l), "=")
		switch key {
		case "ControlGroup":
			group = value
		case "ActiveEnterTimestampMonotonic":
			out.StartedAt = s.startedAt(value)
		}
	}
	if group == "" {
		return out
	}
	dir := filepath.ToSlash(filepath.Join("/sys/fs/cgroup", group))
	if b, err := s.readFile(dir + "/memory.current"); err == nil {
		if n, err := strconv.ParseInt(strings.TrimSpace(string(b)), 10, 64); err == nil {
			out.MemoryBytes = &n
		}
	}
	procs, err := s.readFile(dir + "/cgroup.procs")
	if err != nil {
		return out
	}
	for _, field := range strings.Fields(string(procs)) {
		if pid, err := strconv.Atoi(field); err == nil {
			out.Processes = append(out.Processes, s.process(pid))
		}
	}
	return out
}

// startedAt: the activation time (µs of CLOCK_MONOTONIC) set on the wall clock.
func (s scopeSources) startedAt(monotonic string) time.Time {
	at, err := strconv.ParseInt(monotonic, 10, 64)
	if err != nil || at <= 0 {
		return time.Time{}
	}
	elapsed, err := s.monotonic()
	if err != nil {
		return time.Time{}
	}
	return s.now().Add(-(elapsed - time.Duration(at)*time.Microsecond))
}

func (s scopeSources) process(pid int) ScopeProcess {
	p := ScopeProcess{PID: pid}
	dir := "/proc/" + strconv.Itoa(pid)
	if b, err := s.readFile(dir + "/comm"); err == nil {
		p.Name = strings.TrimSpace(string(b))
	}
	if b, err := s.readFile(dir + "/cmdline"); err == nil {
		p.Argv = strings.FieldsFunc(string(b), func(r rune) bool { return r == 0 })
	}
	// Field 22 of stat; the name (field 2) may hold spaces: count after ")".
	if b, err := s.readFile(dir + "/stat"); err == nil {
		if i := strings.LastIndexByte(string(b), ')'); i >= 0 {
			if f := strings.Fields(string(b)[i+1:]); len(f) > 19 {
				p.Start, _ = strconv.ParseUint(f[19], 10, 64)
			}
		}
	}
	return p
}
