package gemini

// On Linux the relay runs in its own systemd scope (outside the service group), so it survives a restart: its pid and start time,
// and those of `agy acp`, are persisted; the socket is re-adopted only if both still run with the same start time.
// A turn outside a Linux scope counts in TurnsInFlight: `mettre-a-jour` waits for it before restarting.

import (
	"io"
	"os"
	"sort"

	"odea/connector/internal/contract"
)

func (a *Agent) alive(pid int, start string) bool {
	if a.machine == nil || pid <= 0 {
		return false
	}
	v, err := a.machine.ProcessAlive(pid, start)
	if err != nil || !v {
		return false
	}
	seen, _ := a.machine.ProcessStart(pid)
	return start != "" && seen != "" && start == seen
}

// An `agy acp` server at rest, or running a background task outside `session/prompt`, is not busy: it takes the next `session/prompt` at once.
func (a *Agent) turnBusy(c *conversation) bool {
	if c == nil || c.Terminated {
		return false
	}
	return c.inACPTurn || c.awaitsFirst
}

// wouldBeCut: a restart of the service would kill this turn. False for a detached
// ACP relay: it survives and will be re-adopted.
func (a *Agent) wouldBeCut(c *conversation) bool {
	if c == nil || c.Terminated {
		return false
	}
	if c.acp != nil {
		return c.inACPTurn && !c.acp.Detached()
	}
	return a.turnBusy(c)
}

func (a *Agent) TurnsInFlight() []string {
	a.mu.Lock()
	list := make([]*conversation, 0, len(a.convs))
	for _, c := range a.convs {
		list = append(list, c)
	}
	a.mu.Unlock()
	var out []string
	for _, c := range list {
		if !a.wouldBeCut(c) {
			continue
		}
		name := c.Key
		if name == "" {
			name = c.Job
		}
		out = append(out, "tour gemini "+name)
	}
	sort.Strings(out)
	return out
}

func (a *Agent) ResumeTurns() {
	a.resumeACPRelay()
}

func (a *Agent) acknowledgeMessages(c *conversation, ids []string) {
	clean := make([]string, 0, len(ids))
	seen := map[string]bool{}
	for _, id := range ids {
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		clean = append(clean, id)
	}
	if len(clean) == 0 {
		return
	}
	a.mu.Lock()
	c.ToAcknowledge = append(c.ToAcknowledge, clean...)
	a.mu.Unlock()
	a.persist()
	if l, ok := a.deliveries.ByKey(c.Key).(*agentDelivery); ok {
		l.resumeAcks()
	}
}

func (l *agentDelivery) resumeAcks() {
	a := l.tool
	a.mu.Lock()
	c := a.convs[l.key]
	if c == nil || len(c.ToAcknowledge) == 0 {
		a.mu.Unlock()
		return
	}
	ids := append([]string(nil), c.ToAcknowledge...)
	c.ToAcknowledge = nil
	a.mu.Unlock()
	a.persist()
	taken := map[string]bool{}
	l.mu.Lock()
	var newList []string
	for _, id := range ids {
		if id == "" || taken[id] {
			continue
		}
		taken[id] = true
		newList = append(newList, id)
	}
	added := l.addEnteredLocked(newList)
	if len(taken) > 0 {
		rest := l.file[:0]
		for _, e := range l.file {
			if e.id != "" && taken[e.id] {
				continue
			}
			rest = append(rest, e)
		}
		l.file = rest
	}
	l.mu.Unlock()
	if added {
		l.notifyEntry()
	}
}

func (a *Agent) removeAck(key, id string) {
	a.mu.Lock()
	c := a.convs[key]
	if c == nil {
		a.mu.Unlock()
		return
	}
	rest := c.ToAcknowledge[:0]
	for _, x := range c.ToAcknowledge {
		if x != id {
			rest = append(rest, x)
		}
	}
	c.ToAcknowledge = append([]string(nil), rest...)
	a.mu.Unlock()
	a.persist()
}

func (a *Agent) alreadyAcked(key, id string) bool {
	if id == "" {
		return false
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	c := a.convs[key]
	if c == nil {
		return false
	}
	for _, x := range c.ToAcknowledge {
		if x == id {
			return true
		}
	}
	return false
}

func readQueue(path string, max int) string {
	if path == "" {
		return ""
	}
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return ""
	}
	off := int64(0)
	if max > 0 && st.Size() > int64(max) {
		off = st.Size() - int64(max)
	}
	if _, err := f.Seek(off, io.SeekStart); err != nil {
		return ""
	}
	b, err := io.ReadAll(io.LimitReader(f, int64(max)+1))
	if err != nil && len(b) == 0 {
		return ""
	}
	return string(b)
}

var (
	_ contract.TurnsInFlight = (*Agent)(nil)
	_ contract.ResumesTurns  = (*Agent)(nil)
)
