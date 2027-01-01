package turnspine

// Each turn runs in its own systemd scope on Linux, with its output in files: a restarted connector re-adopts a running turn.
// The persisted record is on-disk state: same file names and JSON fields for every tool.

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync/atomic"
	"time"

	"odea/connector/internal/machine"
	"odea/connector/internal/state"
)

type Persisted struct {
	PID        int      `json:"pid,omitempty"`
	Start      string   `json:"start,omitempty"`
	Output     string   `json:"output,omitempty"`
	Errors     string   `json:"errors,omitempty"`
	OutputDir  string   `json:"output_dir,omitempty"`
	PromptFile string   `json:"prompt_file,omitempty"`
	StartedAt  string   `json:"started_at,omitempty"`
	Socket     string   `json:"socket,omitempty"`
	Detached   bool     `json:"detached,omitempty"`
	Scope      string   `json:"scope,omitempty"`
	First      bool     `json:"first,omitempty"`
	Messages   []string `json:"messages,omitempty"`
	// Handed to the running turn, not yet seen entering: a restarted connector never hands them over again.
	Steered map[string][]string `json:"steered,omitempty"`
	Entered map[string][]string `json:"entered,omitempty"`
}

type Tail int

const (
	TurnMissing Tail = iota
	FollowTurn
	ReadTurn
)

var ErrProcessExited = fmt.Errorf("process exited")

func TurnTail(pid int, persistedStart, seenStart string, alive bool) Tail {
	if pid <= 0 {
		return TurnMissing
	}
	if alive && persistedStart != "" && seenStart != "" && persistedStart == seenStart {
		return FollowTurn
	}
	return ReadTurn
}

func TailOf(m interface {
	ProcessAlive(pid int, start string) (bool, error)
	ProcessStart(pid int) (string, error)
}, ev *Persisted) Tail {
	if ev == nil {
		return TurnMissing
	}
	alive, start := false, ""
	if m != nil && ev.PID > 0 {
		v, err := m.ProcessAlive(ev.PID, ev.Start)
		alive = err == nil && v
		start, _ = m.ProcessStart(ev.PID)
	}
	return TurnTail(ev.PID, ev.Start, start, alive)
}

func Alive(m interface {
	ProcessAlive(pid int, start string) (bool, error)
	ProcessStart(pid int) (string, error)
}, pid int, start string) bool {
	if m == nil || pid <= 0 {
		return false
	}
	v, err := m.ProcessAlive(pid, start)
	if err != nil || !v {
		return false
	}
	seen, _ := m.ProcessStart(pid)
	return start != "" && seen != "" && start == seen
}

func TurnBusy[C Conv](s Spine[C], c C) bool {
	if c.SpineTerminated() {
		return false
	}
	if c.SpineTurn() != nil || c.SpineAwaitsFirst() {
		return true
	}
	return c.SpinePersisted() != nil && Alive(s.SpineMachine(), c.SpinePersisted().PID, c.SpinePersisted().Start)
}

func WouldBeCut[C Conv](s Spine[C], c C) bool {
	if c.SpineTerminated() {
		return false
	}
	if s.SpineGoos() == "linux" && c.SpinePersisted() != nil && c.SpinePersisted().Detached {
		return false
	}
	return TurnBusy(s, c)
}

func TurnsInFlight[C Conv](s Spine[C], tool string) []string {
	s.SpineLock()
	list := s.SpineConvs()
	s.SpineUnlock()
	var out []string
	for _, c := range list {
		if !WouldBeCut(s, c) {
			continue
		}
		name := c.SpineKey()
		out = append(out, "tour "+tool+" "+name)
	}
	sort.Strings(out)
	return out
}

func ResumeTurns[C Conv](s Spine[C]) {
	s.SpineLock()
	var list []C
	for _, c := range s.SpineConvs() {
		if c.SpinePersisted() != nil && c.SpinePersisted().PID > 0 && !c.SpineTerminated() {
			list = append(list, c)
		}
	}
	s.SpineUnlock()
	for _, c := range list {
		ResumeOne(s, c)
	}
}

func ResumeOne[C Conv](s Spine[C], c C) {
	s.SpineLock()
	ev := c.SpinePersisted()
	s.SpineUnlock()
	if ev == nil || ev.PID <= 0 {
		return
	}
	name := c.SpineName()
	if TailOf(s.SpineMachine(), ev) == FollowTurn {
		s.SpineLock()
		if ev.First && c.SpineFirstPending() {
			c.SetSpineAwaitsFirst(true)
		}
		s.SpineUnlock()
		s.SpineJournal("spawn %s: turn readopted (pid %d)", name, ev.PID)
		if w, ok := any(s).(Watcher[C]); ok {
			w.SpineWatch(c, ev)
		}
		s.SpineInBackground(func() { FollowToEnd(s, c) })
		s.SpineInBackground(func() { ReapIfChild(s, c, ev.PID) })
		return
	}
	s.SpineJournal("spawn %s: turn assumed dead (pid %d), reading output file", name, ev.PID)
	ConcludeTurn(s, c)
}

func ReapIfChild[C Conv](s Spine[C], c C, pid int) {
	if err := ReapChild(pid); err != nil {
		return
	}
	ConcludeTurn(s, c)
}

func FollowToEnd[C Conv](s Spine[C], c C) {
	for {
		s.SpineLock()
		ev := c.SpinePersisted()
		finished := c.SpineTerminated()
		s.SpineUnlock()
		if ev == nil {
			return
		}
		if finished || TailOf(s.SpineMachine(), ev) != FollowTurn {
			ConcludeTurn(s, c)
			return
		}
		WaitTail(s)
	}
}

func WaitTail[C Conv](s Spine[C]) {
	d := s.SpineFollowStep()
	if d <= 0 {
		d = time.Second
	}
	time.Sleep(d)
}

var OutputStillness = time.Minute

func StillOutput(path string) bool {
	if path == "" {
		return true
	}
	st, err := os.Stat(path)
	return err != nil || time.Since(st.ModTime()) >= OutputStillness
}

func ReconcileTurn[C Conv](s Spine[C], c C) {
	s.SpineLock()
	ev := c.SpinePersisted()
	inMemory := c.SpineTurn() != nil || c.SpineTerminated()
	s.SpineUnlock()
	if ev == nil || inMemory {
		return
	}
	if Alive(s.SpineMachine(), ev.PID, ev.Start) || !StillOutput(ev.Output) {
		return
	}
	s.SpineJournal("conversation %s: turn without live process or changing output, considered finished (pid %d)",
		c.SpineKey(), ev.PID)
	ConcludeTurn(s, c)
}

func WaitQuietOutput(path string) {
	if path == "" {
		return
	}
	if _, err := os.Stat(path); err != nil {
		return
	}
	size, quiet := int64(-2), 0
	end := time.Now().Add(OutputsWait)
	for time.Now().Before(end) && quiet < 5 {
		t := int64(-1)
		if st, err := os.Stat(path); err == nil {
			t = st.Size()
		}
		if t == size {
			quiet++
		} else {
			quiet, size = 0, t
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// Its record is already cleared when the fold runs.
type TurnSettling[C Conv] interface{ SpineSettling(c C, ev *Persisted) }

func ConcludeTurn[C Conv](s Spine[C], c C) {
	s.SpineLock()
	ev := c.SpinePersisted()
	if ev == nil {
		s.SpineUnlock()
		return
	}
	c.SetSpinePersisted(nil)
	c.SetSpineScopes(machine.RememberScope(c.SpineScopes(), ev.Scope))
	finished := c.SpineTerminated()
	if c.SpineTurn() == nil {
		c.SetSpineTurnEnd(s.SpineNowISO())
	}
	s.SpineUnlock()
	s.SpinePersist()
	pruneScopes(s, c)
	defer DeleteOutputs(ev)
	if !finished {
		if k, ok := any(s).(TurnSettling[C]); ok {
			k.SpineSettling(c, ev)
		}
		WaitQuietOutput(ev.Output)
		output := ReadQueue(ev.Output, 1<<20)
		errs := ReadQueue(ev.Errors, 64<<10)
		startedAt, _ := time.Parse(time.RFC3339Nano, ev.StartedAt)
		if ev.First {
			s.SpineRenderFirst(c, output, errs, startedAt, ev.OutputDir)
		} else {
			s.SpineRenderReadopted(c, ev, output, errs, startedAt)
		}
	}
	if ev.First {
		// No lock held around the hooks, as in FollowFirstTurn.
		s.SpineLock()
		c.SetSpineAwaitsFirst(false)
		if bc, ok := any(c).(BaseConv); ok {
			bc.SignalFirstDone()
		}
		s.SpineUnlock()
		s.SpineAfterFirst(c) // the hook alone, no lock held
		s.SpineRestartDelivery(c.SpineKey())
		s.SpineAfterTurn(c) // every turn's end, also a first turn taken back after a restart
	} else if finished {
		s.SpineAfterTurn(c) // terminated meanwhile: no render, still the turn's end
	}
}

func CommandOutsideGroup(offService func(cmd []string, unit string) []string, argv []string, unit string) (cmd []string, detached bool) {
	if offService == nil || len(argv) == 0 {
		return argv, false
	}
	cmd = offService(argv, unit)
	if len(cmd) == 0 || cmd[0] == argv[0] {
		return argv, false
	}
	return cmd, true
}

func LaunchProcess[C Conv](s Spine[C], argv []string, folder string, env []string, unit, input string) (Turn, string, error) {
	argv = s.SpineWrap()(argv, &env)
	cmd, detached := CommandOutsideGroup(s.SpineOffService(), argv, unit)
	scope := ""
	if detached {
		scope = machine.UnitName(unit)
	}
	if s.SpineLaunchFile() == nil {
		t, err := s.SpineStart()(cmd, folder, env, input)
		return t, scope, err
	}
	so, se, err := OutputPaths(s.SpineTurnsRoot(), unit)
	if err != nil {
		return nil, "", err
	}
	t, err := s.SpineLaunchFile()(cmd, folder, env, input, so, se)
	if err != nil {
		return nil, "", err
	}
	return t, scope, nil
}

func DefaultTurnsRoot(tool string) string {
	return filepath.Join(machine.Expand(state.StateDir()), tool+"-tours")
}

func OutputPaths(turnsRoot, unit string) (string, string, error) {
	if err := os.MkdirAll(turnsRoot, 0o700); err != nil {
		return "", "", err
	}
	base := filepath.Join(turnsRoot, state.Safe(unit))
	return base + ".out", base + ".err", nil
}

func Memorize[C Conv](s Spine[C], c C, t Turn, scope string, first bool, messages []string, outputDir, promptFile string, startedAt time.Time) {
	ev := &Persisted{
		Detached:   scope != "",
		Scope:      scope,
		First:      first,
		Messages:   append([]string(nil), messages...),
		OutputDir:  outputDir,
		PromptFile: promptFile,
		StartedAt:  startedAt.UTC().Format(time.RFC3339Nano),
	}
	ev.PID, ev.Output, ev.Errors = t.Fingerprint()
	if ev.PID > 0 && s.SpineMachine() != nil {
		ev.Start, _ = s.SpineMachine().ProcessStart(ev.PID)
	}
	s.SpineLock()
	c.SetSpineTurn(t)
	c.SetSpinePersisted(ev)
	c.SetSpineTurnSince(s.SpineNowISO())
	s.SpineUnlock()
	s.SpinePersist()
	if w, ok := any(s).(Watcher[C]); ok {
		w.SpineWatch(c, ev)
	}
}

func EraseTurn[C Conv](s Spine[C], c C, t Turn) {
	s.SpineLock()
	ev := c.SpinePersisted()
	if c.SpineTurn() == t {
		c.SetSpineTurn(nil)
	}
	if ev != nil && SameTurn(t, ev) {
		c.SetSpinePersisted(nil)
		c.SetSpineScopes(machine.RememberScope(c.SpineScopes(), ev.Scope))
	} else {
		ev = nil
	}
	if c.SpineTurn() == nil && c.SpinePersisted() == nil {
		c.SetSpineTurnEnd(s.SpineNowISO())
	}
	s.SpineUnlock()
	s.SpinePersist()
	pruneScopes(s, c)
	DeleteOutputs(ev)
}

func SameTurn(t Turn, ev *Persisted) bool {
	if t == nil || ev == nil {
		return false
	}
	pid, so, _ := t.Fingerprint()
	return pid == ev.PID && so == ev.Output
}

func AbandonFiles(t Turn, outputDir string) {
	_, so, se := t.Fingerprint()
	DeleteOutputs(&Persisted{Output: so, Errors: se, OutputDir: outputDir})
}

func DeleteOutputs(ev *Persisted) {
	if ev == nil {
		return
	}
	if ev.Output != "" {
		_ = os.Remove(ev.Output)
	}
	if ev.Errors != "" {
		_ = os.Remove(ev.Errors)
	}
	if ev.OutputDir != "" {
		_ = os.RemoveAll(ev.OutputDir)
	}
	if ev.PromptFile != "" {
		_ = os.Remove(ev.PromptFile)
	}
}

func TurnUnitName(tool, name string) string {
	return fmt.Sprintf("odea-%s-%s-%d", tool, name, unitStamp())
}

var lastUnitStamp atomic.Int64

func unitStamp() int64 {
	for {
		last := lastUnitStamp.Load()
		if next := max(time.Now().UnixNano(), last+1); lastUnitStamp.CompareAndSwap(last, next) {
			return next
		}
	}
}
