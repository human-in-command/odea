package opencode

// Steps are added as their events are written, not at the turn's end: a turn in progress is visible, an interrupted turn keeps its finished steps.
// The count's state is persisted; the end of a turn reads only past its offset, so no step is counted twice.

import (
	"odea/connector/internal/tools/turnspine"
	"strings"
)

type counted = turnspine.Counted

func addSteps(t *tokens, r Result, at string) *tokens {
	if r.Steps == 0 {
		return t
	}
	if t == nil {
		t = &tokens{}
	}
	t.Input += r.Usage.Input
	t.Output += r.Usage.Output
	t.CacheRead += r.Usage.CacheRead
	t.CacheWrite += r.Usage.CacheWrite
	if r.Usage.WithCacheWrite {
		t.WithCacheWrite = true
	}
	t.Requests += r.Usage.Requests
	if r.Context > 0 {
		t.Context, t.ContextAt = r.Context, at
	}
	return t
}

// Resets when the output belongs to another turn or is shorter (a restarted
// attempt). `final` also takes a last line without newline.
func advance(st *counted, key, output string, final bool) (*counted, Result) {
	if st == nil || st.Key != key || st.Offset > int64(len(output)) {
		st = &counted{Key: key}
	}
	return advanceTail(st, output[st.Offset:], final)
}

func advanceTail(st *counted, tail string, final bool) (*counted, Result) {
	if !final {
		tail = turnspine.WholeLines(tail)
	}
	r := ParseOutput(tail)
	n := *st
	n.Offset += int64(len(tail))
	n.Steps += r.Steps
	return &n, r
}

func (a *Agent) noteSettling(c *conversation, ev *persistedTurn) {
	a.Mu.Lock()
	c.settling = turnspine.TurnKey(ev)
	c.settlingSteered, c.settlingErrs = turnspine.Hands{}, ""
	if ev != nil {
		c.settlingErrs = ev.Errors
		c.settlingSteered = turnspine.HandsOf(ev)
	}
	a.Mu.Unlock()
}

// The state names its turn, so the end of a turn finds its own state, never
// another turn's.
func (a *Agent) openCount(c *conversation, ev *persistedTurn) {
	key := turnspine.TurnKey(ev)
	if c == nil || key == "" {
		return
	}
	a.Mu.Lock()
	opened := c.Counted == nil || c.Counted.Key != key
	if opened {
		c.Counted = &counted{Key: key}
	}
	a.Mu.Unlock()
	if opened {
		a.persist() // a restart before the first step still finds the turn's own state
	}
}

func (a *Agent) countProgress(c *conversation, ev *persistedTurn) {
	key := turnspine.TurnKey(ev)
	if c == nil || key == "" {
		return
	}
	a.openCount(c, ev)
	a.Mu.Lock()
	st := c.Counted
	a.Mu.Unlock()
	if st.Done {
		return
	}
	tail, size, ok := turnspine.ReadTail(ev.Output, st.Offset)
	if !ok {
		return
	}
	base := st
	if st.Offset > size {
		base = &counted{Key: key, Steps: st.Steps}
	}
	next, r := advanceTail(base, tail, false)
	a.Mu.Lock()
	if c.Counted != st { // the end of the turn (or another look) got there first
		a.Mu.Unlock()
		return
	}
	c.Counted = next
	c.Tokens = addSteps(c.Tokens, r, turnspine.NowISO())
	a.Mu.Unlock()
	if r.Steps > 0 {
		a.persist()
	}
}

func turnOutput(key string) string {
	i := strings.LastIndexByte(key, '|')
	if i < 0 {
		return ""
	}
	return key[:i]
}

// A closed count of this turn ends nothing; an unnamed turn takes the open count,
// never a closed one.
func settleStart(st *counted, key string) (*counted, string, bool) {
	switch {
	case key == "" && st != nil && st.Done:
		return nil, "", true
	case key == "" && st != nil:
		key = st.Key
	case st != nil && st.Key != key:
		st = nil
	case st != nil && st.Done:
		return nil, "", true
	}
	return st, key, false
}

// Reads the file whole beyond the offset: the output given is only a tail the base
// keeps, so it cannot be offset into.
func settleRead(st *counted, key, output string) (*counted, Result) {
	base := st
	if base == nil || base.Key != key {
		base = &counted{Key: key}
	}
	if tail, size, ok := turnspine.ReadTail(turnOutput(key), base.Offset); ok {
		if base.Offset > size {
			base = &counted{Key: key}
		}
		return advanceTail(base, tail, true)
	}
	return advance(st, key, output, true)
}

// The steps beyond the count are added and the count is closed, so a second settling (a restart before the persisted turn is erased) adds nothing. A count of another turn, or none, means this turn was never counted: it is counted whole.
// The file is read outside the lock; if the count moved, it is read again.
func (a *Agent) settleCount(c *conversation, key, output string) {
	if c == nil {
		return
	}
	for {
		a.Mu.Lock()
		seen := c.Counted
		st, k, done := settleStart(seen, key)
		a.Mu.Unlock()
		if done {
			return
		}
		next, r := settleRead(st, k, output)
		a.Mu.Lock()
		if c.Counted != seen { // a look of the watcher got there first: read again
			a.Mu.Unlock()
			continue
		}
		c.Tokens = addSteps(c.Tokens, r, turnspine.NowISO())
		if next.Steps > 0 {
			if c.Tokens == nil {
				c.Tokens = &tokens{}
			}
			c.Tokens.Turns++
		}
		next.Done = true
		c.Counted = next
		a.Mu.Unlock()
		return
	}
}
