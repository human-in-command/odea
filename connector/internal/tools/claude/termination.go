package claude

// Stop only a process checked to carry this session, never on the pid alone.
// Measured on Linux: the desktop app and Remote Control (`claude rc`) hold one `claude` process per conversation in their group; only that process is stopped.
// A terminal, `claude --bg` or `claude --resume -p` process leads its own group, which is stopped.

import (
	"fmt"
	"strings"
	"time"

	"odea/connector/internal/contract"
	"odea/connector/internal/machine"
)

const stopTimeout = 5 * time.Second

func (c *Claude) Modes(id string, _ any) []string {
	if id != "odea/session.terminate" || !machine.ShutdownSupported() || !c.hasPrimitive() {
		return nil
	}
	if _, err := c.machine.ProcessStart(0); contract.IsNotSupported(err) {
		return nil
	}
	return []string{contract.ModeKey, contract.ModePID}
}

func (c *Claude) stop(pid int, start string) (machine.Shutdown, error) {
	if c.stopProc != nil {
		return c.stopProc(pid, start)
	}
	return machine.Stop(c.machine, pid, start, stopTimeout)
}

type endTarget struct {
	pid        int
	start      string
	key        string
	entrypoint string
}

func targetOf(e *RegistryEntry) endTarget {
	pid, _ := pidOf(e.PID)
	key := ""
	if rawIsPresent(e.SessionID) {
		key = rawStr(e.SessionID)
	}
	return endTarget{pid: pid, start: RegistryStart(e), key: key, entrypoint: string(e.Entrypoint)}
}

func (c *Claude) TerminateOutsideLaunch(f contract.EndOutsideLaunch) (*contract.ReportedEnd, error) {
	if !contract.Contains(c.Modes("odea/session.terminate", nil), f.By) {
		return nil, contract.NewRefusal("mode %q not supported on this machine (%s)", f.By, c.machine.Name())
	}
	registry := c.Registry()
	var targets []endTarget
	key := f.SessionKey
	switch f.By {
	case contract.ModeKey:
		if key == "" {
			return nil, contract.NewRefusal("termination by key without session key")
		}
		for _, e := range registry {
			if rawEqualString(e.SessionID, key) {
				targets = append(targets, targetOf(e))
			}
		}
	case contract.ModePID:
		if f.PID <= 1 {
			return nil, contract.NewRefusal("terminate by pid without valid pid")
		}
		for _, e := range registry {
			if !rawEqualInt(e.PID, f.PID) {
				continue
			}
			x := targetOf(e)
			switch {
			case key != "" && x.key != key:
				return nil, contract.NewRefusal("process %d holds another session (%s…, expected %s…): nothing stopped",
					f.PID, contract.Prefix(x.key, 8), contract.Prefix(key, 8))
			case key == "" && f.Cwd == "":
				return nil, contract.NewRefusal("neither key nor folder to verify that process %d belongs to this session: nothing stopped", f.PID)
			case key == "":
				folder := string(e.Cwd)
				if folder != f.Cwd {
					return nil, contract.NewRefusal("process %d runs in another folder (%s, expected %s): different session, nothing stopped",
						f.PID, folder, f.Cwd)
				}
			}
			targets = append(targets, x)
			key = x.key
		}
	default:
		return nil, contract.NewRefusal("unknown termination mode: %s", f.By)
	}
	if liv := c.deliveries.ByKey(key); liv != nil && f.SessionID != 0 && liv.SessionID() != 0 && liv.SessionID() != f.SessionID {
		return nil, contract.NewRefusal("key %s… is served for Odea session %d, not %d: nothing stopped",
			contract.Prefix(key, 8), liv.SessionID(), f.SessionID)
	}
	if len(targets) == 0 {
		if f.By == contract.ModeKey {
			if r := c.launchedByKey(key); r != nil {
				if c.isFinished(r) {
					return &contract.ReportedEnd{Key: key, Detail: "no live process; conversation " +
						contract.Prefix(key, 8) + "… already ended"}, nil
				}
				c.decideEnd(key)
				c.erase(key)
				return &contract.ReportedEnd{Key: key, Detail: "no live process; conversation " +
					contract.Prefix(key, 8) + "… removed from connector wake-ups"}, nil
			}
		}
		who := "key " + contract.Prefix(key, 8) + "…"
		if f.By == contract.ModePID {
			who = fmt.Sprintf("pid %d", f.PID)
		}
		return nil, contract.NewRefusal("session unknown on this machine (%s): no live process in ~/.claude/sessions", who)
	}
	// The end is decided BEFORE the signal: the delivery polling will not take the
	// death for an observed end, and the connector will no longer wake it.
	cancel := c.decideEnd(key)
	var doneSet []string
	for _, x := range targets {
		r, err := c.stop(x.pid, x.start)
		if err != nil {
			if len(doneSet) == 0 {
				cancel()
			}
			if contract.IsNotSupported(err) {
				return nil, contract.NewRefusal("%v", err)
			}
			if _, ok := err.(*contract.Refusal); ok {
				return nil, err
			}
			if _, ok := err.(*contract.Failure); ok {
				return nil, err
			}
			return nil, contract.NewFailure("stopping process %d: %v", x.pid, err)
		}
		doneSet = append(doneSet, fmt.Sprintf("process %d%s %s", x.pid, origin(x.entrypoint), r))
	}
	c.erase(key)
	c.journal("session %s… terminated outside spawn (%s): %s", contract.Prefix(key, 8), f.By, strings.Join(doneSet, ", "))
	return &contract.ReportedEnd{Key: key, Detail: "stopped: " + strings.Join(doneSet, ", ")}, nil
}

func origin(entrypoint string) string {
	switch entrypoint {
	case "claude-desktop":
		return " (desktop app: its conversation only)"
	case "sdk-cli":
		return " (Remote Control: its conversation only)"
	case "":
		return ""
	}
	return " (" + entrypoint + ")"
}

func (c *Claude) isFinished(r *launchedConversation) bool {
	c.lmu.Lock()
	defer c.lmu.Unlock()
	return r.Terminated
}

// Returns the cancel function, for a stop that fails before any signal.
func (c *Claude) decideEnd(key string) func() {
	// A signal from these processes is not a resume.
	carried := c.processOf(key)
	c.lmu.Lock()
	defer c.lmu.Unlock()
	if r := c.byKey(key); r != nil {
		before := r.Terminated
		r.Terminated = true
		r.endPIDs = carried
		c.persist()
		return func() {
			c.lmu.Lock()
			defer c.lmu.Unlock()
			r.Terminated = before
			c.persist()
		}
	}
	if c.decidedEnds == nil {
		c.decidedEnds = map[string]bool{}
	}
	before := c.decidedEnds[key]
	c.decidedEnds[key] = true
	return func() {
		c.lmu.Lock()
		defer c.lmu.Unlock()
		if !before {
			delete(c.decidedEnds, key)
		}
	}
}

func (c *Claude) endDecided(key string) bool {
	c.lmu.Lock()
	defer c.lmu.Unlock()
	return c.decidedEnds[key]
}
