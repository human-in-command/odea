package vibe

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	"odea/connector/internal/contract"
	"odea/connector/internal/state"
	"odea/connector/internal/tools/turnspine"
)

type persistedTurn = turnspine.Persisted
type tailOfTurn = turnspine.Tail

const (
	turnMissing = turnspine.TurnMissing
	followTurn  = turnspine.FollowTurn
	readTurn    = turnspine.ReadTurn
)

var errProcessExited = turnspine.ErrProcessExited

func (a *Agent) alive(pid int, start string) bool { return turnspine.Alive(a.machine, pid, start) }

func (a *Agent) turnBusy(c *conversation) bool { return turnspine.TurnBusy(a, c) }

func (a *Agent) TurnsInFlight() []string { return turnspine.TurnsInFlight(a, "vibe") }

func (a *Agent) ResumeTurns() { turnspine.ResumeTurns(a) }

func (a *Agent) reconcileTurn(c *conversation) { turnspine.ReconcileTurn(a, c) }

func (a *Agent) concludeTurn(c *conversation) { turnspine.ConcludeTurn(a, c) }

func (a *Agent) launchProcess(argv []string, folder string, env []string, unit, input string) (currentTurn, string, error) {
	return turnspine.LaunchProcess(a, argv, folder, env, unit, input)
}

func (a *Agent) turnsRoot() string {
	if a.turnsFolder != "" {
		return a.turnsFolder
	}
	return turnspine.DefaultTurnsRoot("vibe")
}

func (a *Agent) exportDirFor(unit string) string {
	if a.launchFile == nil && a.turnsFolder == "" {
		return ""
	}
	d := a.turnsRoot()
	if err := os.MkdirAll(d, 0o700); err != nil {
		return ""
	}
	return filepath.Join(d, state.Safe(unit)+".dir")
}

func (a *Agent) memorize(c *conversation, t currentTurn, scope string, first bool, messages []string, outputDir, promptFile string, startedAt time.Time) {
	turnspine.Memorize(a, c, t, scope, first, messages, outputDir, promptFile, startedAt)
}

func (a *Agent) eraseTurn(c *conversation, t currentTurn) { turnspine.EraseTurn(a, c, t) }

func abandonFiles(t currentTurn, outputDir string) { turnspine.AbandonFiles(t, outputDir) }

func turnUnitName(c *conversation) string {
	name := c.Job
	if name == "" {
		name = c.Key
	}
	return turnspine.TurnUnitName("vibe", name)
}

func stopPid(pid int) error { return turnspine.StopPid(pid) }

func (a *Agent) acknowledgeMessages(c *conversation, ids []string) {
	turnspine.Acknowledge(a, c.SpineKey(), ids)
}

var (
	_ contract.TurnsInFlight = (*Agent)(nil)
	_ contract.ResumesTurns  = (*Agent)(nil)
)

func (a *Agent) renderPersistedResume(c *conversation, ev *persistedTurn, output, errs string, startedAt time.Time) {
	r, errs := a.collectResult(c, output, errs, errProcessExited, ev.OutputDir, startedAt)
	a.noteResult(c, r)
	name := c.Key
	if name == "" {
		name = c.Job
	}
	if err := r.Err(); err != nil {
		a.reportRateLimit(c, r)
		err = withErrors(fmt.Errorf("%w (readopted)", err), errs)
		a.journal("conversation %s: readopted resume turn failed, %d message(s) to retry: %v",
			name, len(ev.Messages), contract.JournalCause(err.Error()))
		if !a.refusedKey(c, false, r.ErrStatus, err.Error()) && !r.RateLimited() {
			a.TurnFailed(c.Key, false, err.Error())
		}
		return
	}
	a.journal("conversation %s: readopted resume turn completed (%s)", name, a.saidReply(c, r.Text))
	a.reportKeyAccepted(c)
	a.acknowledgeMessages(c, ev.Messages)
}

func turnTail(pid int, persistedStart, seenStart string, alive bool) tailOfTurn {
	return turnspine.TurnTail(pid, persistedStart, seenStart, alive)
}
