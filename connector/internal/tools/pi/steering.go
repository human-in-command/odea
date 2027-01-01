package pi

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"odea/connector/internal/tools/turnspine"
)

// Windows has no relay: its turns keep `--mode json` and the queue.
func (a *Agent) relaysTurns() bool { return a.Goos != "windows" }

func (a *Agent) turnArgvAndPrompt(goos, bin string, t Turn, unitHint string) ([]string, turnspine.PromptFile, error) {
	none := turnspine.PromptFile{}
	argv, err := PiCommand(goos, bin, t)
	if err != nil {
		return nil, none, err
	}
	root := a.SpineTurnsRoot()
	if !a.relaysTurns() {
		prompt, err := turnspine.PipePrompt(root, safeName(unitHint), cleanPrompt(t.Invite))
		return argv, prompt, err
	}
	self, err := os.Executable()
	if err != nil || self == "" {
		return nil, none, fmt.Errorf("pi not started: the connector cannot locate its own program, which hands pi its text (%w): restart the connector, then retry", err)
	}
	path, err := turnspine.WritePrompt(root, safeName(unitHint), promptLine(t.Invite)+"\n")
	if err != nil {
		return nil, none, err
	}
	engine := append([]string{bin}, rpcArgs(t)...)
	return relayArgv(self, path, engine), turnspine.PromptFile{Path: path}, nil
}

var unsafeRe = regexp.MustCompile(`[^0-9A-Za-z_.-]`)

func safeName(s string) string { return unsafeRe.ReplaceAllString(s, "_") }

func (a *Agent) registerTurn(t *relayTurn) {
	a.tmu.Lock()
	defer a.tmu.Unlock()
	if a.turns == nil {
		a.turns = map[string]*relayTurn{}
	}
	a.turns[t.out] = t
}

func (a *Agent) forgetTurn(t *relayTurn) {
	a.tmu.Lock()
	defer a.tmu.Unlock()
	if a.turns[t.out] == t {
		delete(a.turns, t.out)
	}
}

func (a *Agent) turnByOut(out string) *relayTurn {
	a.tmu.Lock()
	defer a.tmu.Unlock()
	return a.turns[out]
}

func (a *Agent) liveTurn(key string) *relayTurn {
	a.Mu.Lock()
	c := a.Convs[key]
	var out string
	if c != nil && !c.SpineTerminated() {
		if ev := c.SpinePersisted(); ev != nil {
			out = ev.Output
		}
	}
	a.Mu.Unlock()
	if out == "" {
		return nil
	}
	if t := a.turnByOut(out); t != nil && t.takesInput() {
		return t
	}
	return nil
}

var steerSpec = turnspine.SteerSpec{
	Header:      batchHeader,
	Text:        turnspine.SteerText,
	MarkerID:    turnspine.MarkerIDRe,
	ConfirmWait: steerConfirmWait,
}

// Handed messages count as received only once they show in the turn's events (RPC `steer`: before Pi's next model call).
func (a *Agent) SteerWaiting(key string) bool {
	t := a.liveTurn(key)
	if t == nil {
		return false
	}
	return turnspine.SteerWaiting(&a.Core, key, t, t.hands, steerSpec)
}

func (a *Agent) SpineWatch(c *conversation, ev *turnspine.Persisted) {
	if ev == nil || ev.Output == "" || !a.relaysTurns() {
		return
	}
	if t := a.turnByOut(ev.Output); t != nil {
		if ev.Socket != t.socket {
			a.Mu.Lock()
			ev.Socket = t.socket
			a.Mu.Unlock()
			a.Persist()
		}
		return
	}
	if ev.Socket == "" || strings.TrimSpace(ev.Socket) == "" {
		return
	}
	socket, out, errs, key := ev.Socket, ev.Output, ev.Errors, c.SpineKey()
	a.Mu.Lock()
	hands := turnspine.HandsOf(ev)
	a.Mu.Unlock()
	a.SpineInBackground(func() {
		if _, err := os.Stat(socket); err != nil && a.dial == nil {
			return
		}
		if _, err := a.plugTurnRestoring(socket, out, errs, key, hands); err != nil {
			a.SpineJournal("turn %s: relay not plugged back (%v)", filepath.Base(out), err)
		}
	})
}

func (a *Agent) shutdownEngine(pid int) error {
	if a.terminate != nil {
		return a.terminate(pid)
	}
	return terminatePid(pid)
}
