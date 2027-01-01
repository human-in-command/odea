package grok

// Steps are counted while the turn runs (persisted on the conversation, see turnspine.Counted), so
// an interrupted or restarted turn keeps the steps it finished. The end of the turn reads only what
// lies beyond the offset, so no step is counted twice.

import (
	"odea/connector/internal/tools/turnspine"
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

// Only whole lines are read unless `final`, which also takes a last line without newline.
func advanceTail(st *counted, tail string, final bool) (*counted, Result) {
	if !final {
		tail = turnspine.WholeLines(tail)
	}
	r := parseTurn(tail, st.Steps == 0)
	n := *st
	n.Offset += int64(len(tail))
	n.Steps += r.Steps
	return &n, r
}

// The state names its turn, so the end of a turn finds its own state, never another turn's.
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
		a.Persist() // a restart before the first step still finds the turn's own state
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
	if st == nil || st.Done {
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
	if r.Steps > 0 && st.Steps == 0 {
		c.Tokens.Turns++ // a turn is counted once, at its first step
	}
	a.Mu.Unlock()
	if r.Steps > 0 {
		a.Persist()
	}
}

// The steps beyond the counted offset are read from the output file: the fold's `output` is only
// its last mebibyte. Settling closes the count: a later settle or look adds nothing; another turn's
// count means this turn is counted whole, and a turn with no output file is counted whole once, at its end.
func (a *Agent) settleCount(c *conversation, ev *persistedTurn, output string) {
	if c == nil {
		return
	}
	key := turnspine.TurnKey(ev)
	if key == "" {
		a.Mu.Lock()
		r := parseTurn(output, true)
		c.Tokens = addSteps(c.Tokens, r, turnspine.NowISO())
		if r.Steps > 0 {
			c.Tokens.Turns++
		}
		a.Mu.Unlock()
		return
	}
	for {
		a.Mu.Lock()
		raw := c.Counted
		st := raw
		if st != nil && st.Key != key {
			st = nil
		}
		a.Mu.Unlock()
		if st != nil && st.Done {
			return
		}
		if final, applied := a.settlePiece(c, ev, key, raw, st); applied && final {
			return
		}
	}
}

// Read outside the lock, a bounded piece at a time. A false `applied` means another look moved the
// count on first: the caller starts again from the state it finds.
func (a *Agent) settlePiece(c *conversation, ev *persistedTurn, key string, raw, st *counted) (final, applied bool) {
	offset := int64(0)
	if st != nil {
		offset = st.Offset
	}
	chunk, size, ok := turnspine.ReadTail(ev.Output, offset)
	base := st
	if base == nil {
		base = &counted{Key: key}
	}
	if ok && base.Offset > size {
		base = &counted{Key: key, Steps: base.Steps}
	}
	final = !ok || base.Offset+int64(len(chunk)) >= size
	next, r := advanceTail(base, chunk, final)
	if !final && next.Offset == base.Offset { // one line longer than the piece: take it whole
		final = true
		next, r = advanceTail(base, chunk, true)
	}
	next.Done = final
	a.Mu.Lock()
	defer a.Mu.Unlock()
	if c.Counted != raw {
		return false, false
	}
	c.Tokens = addSteps(c.Tokens, r, turnspine.NowISO())
	if r.Steps > 0 && base.Steps == 0 {
		c.Tokens.Turns++ // a turn is counted once, at its first step
	}
	c.Counted = next
	return final, true
}

// Kept until the readopted fold that is about to count it uses it.
func (a *Agent) noteSettling(c *conversation, ev *persistedTurn) {
	a.Mu.Lock()
	c.settling = ev
	a.Mu.Unlock()
}

func (a *Agent) watchTurnHook(c *conversation, ev *persistedTurn) {
	a.openCount(c, ev)
	go a.countWhileRunning(c, ev)
}

// Stops once the turn is concluded: the end of the turn counts the rest.
func (a *Agent) countWhileRunning(c *conversation, ev *persistedTurn) {
	for {
		a.Mu.Lock()
		current, finished := c.SpinePersisted() == ev, c.SpineTerminated()
		a.Mu.Unlock()
		if !current {
			return
		}
		a.countProgress(c, ev)
		if finished {
			return
		}
		a.waitTail()
	}
}

func (a *Agent) waitTail() { turnspine.WaitTail(&a.Core) }
