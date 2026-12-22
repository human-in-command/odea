package grok

// Counting the steps of a turn while it runs. A step is one model response: its
// `usage` event carries the tokens it used. They are added to the conversation's
// total as the events are written, not when the turn ends, so a turn in progress
// is visible, an interrupted turn keeps the steps it finished, and a connector
// restarted mid-turn resumes the count where it stopped.
//
// The state of the count lives on the conversation (persisted), see
// turnspine.Counted: the turn it counts, how far into its output it has read,
// and how many steps that was. The end of the turn reads only what lies beyond
// that offset, so no step is ever counted twice. The final total of a turn is
// the sum of its steps, whether they were counted live or at its end.

import (
	"odea/connector/internal/tools/turnspine"
)

// counted: the turn's count state, shared with the other adapters.
type counted = turnspine.Counted

// addSteps (pure): the usage of steps added to the total; the context follows the
// last step.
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

// advance (pure): the part of a turn's output not yet counted. The state is
// reset when it names another turn, or when the output is shorter than what was
// read (a restarted attempt): that output is counted from its start.
func advance(st *counted, key, output string, final bool) (*counted, Result) {
	if st == nil || st.Key != key || st.Offset > int64(len(output)) {
		st = &counted{Key: key}
	}
	return advanceTail(st, output[st.Offset:], final)
}

// advanceTail (pure): the bytes written after the state's offset, counted. Only
// whole lines are read unless `final`, which also takes a last line without
// newline.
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

// openCount: the count of a turn starts with the turn (its watcher, also after a
// restart). The state names this turn, so the end of a turn finds its own state
// and never one of another turn.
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

// countProgress: adds to the conversation the steps the turn's output has
// written since the last look.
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
	if st.Offset > size { // the output restarted: counted again from its start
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

// settleCount: the end of a turn. The steps its output file holds beyond what was
// counted are added, read from the file (the fold's `output` is only its last
// mebibyte, so it cannot be indexed by the offset). The count is closed: a second
// settling of the same turn and a late look of the watcher add nothing. A count of
// ANOTHER turn means this turn is counted whole. A turn with no output file has no
// key: its `output` is counted whole, once, at its end.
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

// settlePiece: one piece of the rest of the turn's output file, read outside the
// lock, a bounded piece at a time (more comes back when the rest is longer). It
// reports whether that piece closed the count, and false when another look moved
// the count on first: the caller starts again from the state it finds.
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
	if ok && base.Offset > size { // the output restarted: counted again from its start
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

// noteSettling: the Settling hook of the base — the persisted turn a readopted
// fold is about to count, kept until that fold uses it.
func (a *Agent) noteSettling(c *conversation, ev *persistedTurn) {
	a.Mu.Lock()
	c.settling = ev
	a.Mu.Unlock()
}

// watchTurnHook: the Watch hook of the base — the turn's steps are counted as its
// output grows, from the moment the turn starts.
func (a *Agent) watchTurnHook(c *conversation, ev *persistedTurn) {
	a.openCount(c, ev)
	go a.countWhileRunning(c, ev)
}

// countWhileRunning: looks at the turn's output until the turn is concluded (its
// persisted record is gone), then stops: the end of the turn counts the rest.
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
