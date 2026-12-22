package vibe

import (
	"odea/connector/internal/contract"
	"odea/connector/internal/tools/turnspine"
)

// -- end ---------------------------------------------------------------------------------

func done(t currentTurn) bool {
	select {
	case <-t.Finished():
		return true
	default:
		return false
	}
}

// Terminate: contract.Terminates.
func (a *Agent) Terminate(target contract.TerminateTarget) (string, error) {
	job := target.Job
	key := target.SessionKey
	a.mu.Lock()
	c := a.byJob[job]
	if c == nil && key != "" {
		c = a.convs[key]
	}
	if c == nil {
		a.mu.Unlock()
		if KeyRe.MatchString(key) {
			a.retain(&conversation{Key: key, Terminated: true})
			return "conversation " + key + ": no turn in progress, will not resume", nil
		}
		return "", contract.NewRefusal("spawn %s unknown to this connector", job)
	}
	name := c.Key
	if c.Terminated {
		a.mu.Unlock()
		return "conversation " + name + ": already ended, nothing to stop", nil
	}
	c.Terminated = true
	t := c.turn
	ev := c.Persisted
	a.mu.Unlock()
	a.persist()
	ended, err := a.endTurn(c, t, ev)
	if err != nil {
		return "", contract.NewFailure("cannot stop turn for %s: %v", name, err)
	}
	return "conversation " + name + ": " + ended + "; will not resume" + turnspine.EndScopes(a, c, target.StopLeftovers), nil
}

// endTurn: stops the turn of a conversation just ended, if it still runs, and
// says what was done.
func (a *Agent) endTurn(c *conversation, t currentTurn, ev *persistedTurn) (string, error) {
	const stopped = "running turn stopped (process tree)"
	if t != nil && !done(t) && t.Active() {
		if err := t.Stop(); err != nil {
			return "", err
		}
		a.eraseTurn(c, t)
		return stopped, nil
	}
	if ev != nil && a.alive(ev.PID, ev.Start) {
		if err := stopPid(ev.PID); err != nil {
			return "", err
		}
		a.concludeTurn(c)
		return stopped, nil
	}
	a.concludeTurn(c)
	return "turn already finished, no process to stop", nil
}

var (
	_ contract.Tool                 = (*Agent)(nil)
	_ contract.Launches             = (*Agent)(nil)
	_ contract.Terminates           = (*Agent)(nil)
	_ contract.Delivers             = (*Agent)(nil)
	_ contract.ReadsContext         = (*Agent)(nil)
	_ contract.ReadsModel           = (*Agent)(nil)
	_ contract.ReadsTurnState       = (*Agent)(nil)
	_ contract.ReadsActivity        = (*Agent)(nil)
	_ contract.ReadsTokens          = (*Agent)(nil)
	_ contract.ReportsExhaustedPlan = (*Agent)(nil)
	_ contract.ModelCatalog         = (*Agent)(nil)
)
