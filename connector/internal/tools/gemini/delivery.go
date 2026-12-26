package gemini

import (
	"fmt"
	"strings"
	"sync"
	"time"

	"odea/connector/internal/contract"
)

type entry struct {
	id     string
	thread string // the pointer of a cut message
	text   string
}

const ackGenerationSize = 512

type agentDelivery struct {
	tool *Agent
	key  string

	mu             sync.Mutex
	sid            int64
	file           []entry
	inFlight       map[string]int
	entered        []string
	onEntry        func()
	acks           map[string]bool
	acksPrev       map[string]bool
	inProgress     bool
	restartPending bool // a wake-up arrived during a delivery turn: it is not lost
	closed         bool
	failures       int
	next           time.Time
	retryTimer     *time.Timer
	retryAt        time.Time
}

// SetOnEntry: registers a wake-up callback fired whenever new entered IDs
// become available for collection.
func (l *agentDelivery) SetOnEntry(fn func()) {
	l.mu.Lock()
	l.onEntry = fn
	hasEntered := len(l.entered) > 0
	l.mu.Unlock()
	if fn != nil && hasEntered {
		fn()
	}
}

func (l *agentDelivery) notifyEntry() {
	l.mu.Lock()
	fn := l.onEntry
	l.mu.Unlock()
	if fn != nil {
		fn()
	}
}

// markEntered: records `ids` among the entered messages (without duplicates,
// even if the entry is observed first on the stream or by PostInvocation then at
// the end of the turn).
func (l *agentDelivery) markEntered(ids []string) {
	if len(ids) == 0 {
		return
	}
	l.mu.Lock()
	added := l.addEnteredLocked(ids)
	l.mu.Unlock()
	if added {
		l.notifyEntry()
	}
}

// confirmACPEntry: marks `ids` as entered and resets the failure counter as
// soon as the real execution of an ACP prompt is confirmed.
func (l *agentDelivery) confirmACPEntry(ids []string) {
	l.mu.Lock()
	l.failures, l.next = 0, time.Time{}
	added := l.addEnteredLocked(ids)
	l.mu.Unlock()
	if added {
		l.notifyEntry()
	}
}

func (l *agentDelivery) addInFlightLocked(batch []entry) {
	if l.inFlight == nil {
		l.inFlight = map[string]int{}
	}
	for _, e := range batch {
		if e.id != "" {
			l.inFlight[e.id]++
		}
	}
}

func (l *agentDelivery) removeInFlightLocked(batch []entry) {
	if len(l.inFlight) == 0 {
		return
	}
	for _, e := range batch {
		if e.id == "" {
			continue
		}
		if n := l.inFlight[e.id]; n <= 1 {
			delete(l.inFlight, e.id)
		} else {
			l.inFlight[e.id] = n - 1
		}
	}
}

func (l *agentDelivery) releaseInFlight(batch []entry) {
	l.mu.Lock()
	l.removeInFlightLocked(batch)
	l.mu.Unlock()
}

func (l *agentDelivery) isAckedLocked(id string) bool {
	return id != "" && (l.acks[id] || l.acksPrev[id])
}

func (l *agentDelivery) appendEnteredLocked(id string) bool {
	if id == "" {
		return false
	}
	for _, e := range l.entered {
		if e == id {
			return false
		}
	}
	l.entered = append(l.entered, id)
	return true
}

func (l *agentDelivery) addEnteredLocked(ids []string) bool {
	if l.acks == nil {
		l.acks = map[string]bool{}
	}
	added := false
	for _, id := range ids {
		if id == "" || l.isAckedLocked(id) {
			continue
		}
		if len(l.acks) >= ackGenerationSize {
			l.acksPrev = l.acks
			l.acks = map[string]bool{}
		}
		l.acks[id] = true
		l.entered = append(l.entered, id)
		added = true
	}
	return added
}

// takeInTurn: called by `odea cale gemini apres-invocation` during a turn in
// progress — takes off the queue the batch that fits, marks its messages as entered
// at once and returns the text to inject (`""`: nothing waiting).
func (l *agentDelivery) takeInTurn(c *conversation) string {
	a := l.tool
	a.beginPostInvocation(c)
	defer a.endPostInvocation(c)

	l.mu.Lock()
	if l.closed || len(l.file) == 0 {
		l.mu.Unlock()
		return ""
	}
	rawBatch, waits, note := batchThatFits(l.file, batchBudget(a.goos), a.goos)
	l.file = waits
	var batch []entry
	var ids []string
	for _, e := range rawBatch {
		if l.isAckedLocked(e.id) {
			continue
		}
		batch = append(batch, e)
		if e.id != "" {
			ids = append(ids, e.id)
		}
	}
	if len(batch) == 0 {
		l.mu.Unlock()
		return ""
	}
	l.failures, l.next = 0, time.Time{}
	added := l.addEnteredLocked(ids)
	sid := l.sid
	l.mu.Unlock()
	if added {
		l.notifyEntry()
	}
	a.noteACPInjection(c)
	if note != "" {
		a.journal("conversation %s : %s", l.key, note)
	}
	a.mu.Lock()
	name := c.Code
	if c.SID > 0 {
		sid = c.SID
	}
	a.mu.Unlock()
	if name == "" {
		name = fmt.Sprint(sid)
	}
	parts := make([]string, 0, 1+len(batch))
	parts = append(parts, batchHeader(name))
	for _, e := range batch {
		parts = append(parts, e.text)
	}
	a.journal("conversation %s: %d message(s) delivered mid-turn (PostInvocation hook)", l.key, len(batch))
	return strings.Join(parts, "\n\n")
}

// isBusy: an active model turn is already running on this conversation (false
// when an ACP session/prompt is only waiting for a background task).
func (a *Agent) isBusy(key string) bool {
	a.mu.Lock()
	c := a.convs[key]
	a.mu.Unlock()
	return a.busyForDelivery(c)
}

func (l *agentDelivery) Deliver(text string, msg *contract.DeliveryMessage) error {
	var id, thread string
	if msg != nil {
		id = msg.ID
		thread = msg.Thread
	}
	if id != "" && l.tool.alreadyAcked(l.key, id) {
		l.mu.Lock()
		added := l.addEnteredLocked([]string{id})
		if l.appendEnteredLocked(id) {
			added = true
		}
		l.mu.Unlock()
		l.tool.removeAck(l.key, id)
		if added {
			l.notifyEntry()
		}
		return nil
	}
	l.mu.Lock()
	if l.isAckedLocked(id) {
		added := l.appendEnteredLocked(id)
		l.mu.Unlock()
		if added {
			l.notifyEntry()
		}
		return nil
	}
	if id != "" && l.inFlight[id] > 0 {
		l.mu.Unlock()
		return nil
	}
	for _, e := range l.file {
		if id != "" && e.id == id {
			l.mu.Unlock()
			return nil
		}
	}
	for _, e := range l.entered {
		if id != "" && e == id {
			l.mu.Unlock()
			return nil
		}
	}
	if !l.closed {
		l.file = append(l.file, entry{id, thread, text})
		l.restartLocked()
	}
	l.mu.Unlock()
	return nil
}

// inBackground: work of the agent outside the call that triggered it, counted in
// a.travaux.
func (a *Agent) inBackground(f func()) {
	a.jobs.Add(1)
	go func() {
		defer a.jobs.Done()
		f()
	}()
}

func (l *agentDelivery) restartLocked() {
	if !l.closed {
		l.tool.inBackground(l.push)
	}
}

// restart: a delivery attempt, in the background.
func (l *agentDelivery) restart() {
	l.mu.Lock()
	l.restartLocked()
	l.mu.Unlock()
}

// failureWait: the initial delay before a new attempt after a failed turn
// (doubled on each consecutive failure up to 10 min).
var failureWait = 30 * time.Second

func (l *agentDelivery) filterUnackedLocked(batch []entry) []entry {
	alreadyQueued := map[string]bool{}
	for _, e := range l.file {
		if e.id != "" {
			alreadyQueued[e.id] = true
		}
	}
	var redeliver []entry
	seen := map[string]bool{}
	for _, e := range batch {
		if e.id != "" {
			if l.isAckedLocked(e.id) || alreadyQueued[e.id] || seen[e.id] {
				continue
			}
			seen[e.id] = true
		}
		redeliver = append(redeliver, e)
	}
	return redeliver
}

func (l *agentDelivery) requeueLocked(batch []entry) time.Duration {
	if l.closed {
		return 0
	}
	redeliver := l.filterUnackedLocked(batch)
	if len(redeliver) == 0 {
		return 0
	}
	l.file = append(redeliver, l.file...)
	l.failures++
	d := failureWait << min(l.failures-1, 5)
	d = min(d, 10*time.Minute)
	l.next = time.Now().Add(d)
	return d
}

func (l *agentDelivery) stopRetryTimerLocked() {
	if l.retryTimer != nil {
		l.retryTimer.Stop()
		l.retryTimer = nil
		l.retryAt = time.Time{}
	}
}

func (l *agentDelivery) scheduleRetryLocked(d time.Duration) {
	if l.closed || d <= 0 {
		return
	}
	target := time.Now().Add(d)
	if l.retryTimer != nil && !target.Before(l.retryAt) {
		return
	}
	l.stopRetryTimerLocked()
	var t *time.Timer
	t = time.AfterFunc(d, func() {
		l.mu.Lock()
		if l.closed || l.retryTimer != t {
			l.mu.Unlock()
			return
		}
		l.retryTimer = nil
		l.retryAt = time.Time{}
		l.restartLocked()
		l.mu.Unlock()
	})
	l.retryTimer = t
	l.retryAt = target
}

// failInFlightACP: releases the in-flight state of an ACP batch that failed
// asynchronously and, if its messages had not entered yet, puts them back at the
// head of the queue atomically with exponential backoff.
func (l *agentDelivery) failInFlightACP(batch []entry, alreadyEntered bool) {
	l.mu.Lock()
	l.removeInFlightLocked(batch)
	var d time.Duration
	if !alreadyEntered {
		d = l.requeueLocked(batch)
	}
	if d > 0 {
		l.scheduleRetryLocked(d)
	}
	l.mu.Unlock()
}

func (l *agentDelivery) claimNextBatchLocked() ([]entry, string, bool) {
	if l.inProgress {
		l.restartPending = true
		return nil, "", false
	}
	if l.closed || len(l.file) == 0 {
		l.stopRetryTimerLocked()
		return nil, "", false
	}
	if now := time.Now(); now.Before(l.next) {
		l.scheduleRetryLocked(l.next.Sub(now))
		return nil, "", false
	}
	l.stopRetryTimerLocked()
	l.restartPending = false
	batch, waits, note := batchThatFits(l.file, batchBudget(l.tool.goos), l.tool.goos)
	l.file = waits
	l.addInFlightLocked(batch)
	l.inProgress = true
	return batch, note, true
}

// push: a resume turn for what is waiting, if there is not one already. The
// batch is what fits within the limit (batchThatFits); the rest waits at the head of
// the queue for the next turn, and only what went out is acknowledged.
func (l *agentDelivery) push() {
	l.mu.Lock()
	if l.inProgress {
		// A delivery turn is in flight: it may have seen "first turn in progress" just
		// before the latter finished. This wake-up (the end of the first turn, a new
		// message) is entrusted to it, so that it retries when it ends rather than after
		// resumeWait.
		l.restartPending = true
		l.mu.Unlock()
		return
	}
	if l.closed || len(l.file) == 0 {
		l.stopRetryTimerLocked()
		l.mu.Unlock()
		return
	}
	if now := time.Now(); now.Before(l.next) {
		l.scheduleRetryLocked(l.next.Sub(now))
		l.mu.Unlock()
		return
	}
	l.mu.Unlock()

	if l.tool.isBusy(l.key) {
		l.mu.Lock()
		if !l.closed && len(l.file) > 0 {
			l.scheduleRetryLocked(resumeWait)
		}
		l.mu.Unlock()
		return
	}

	l.mu.Lock()
	batch, note, claimed := l.claimNextBatchLocked()
	l.mu.Unlock()
	if !claimed {
		return
	}
	if note != "" {
		l.tool.journal("conversation %s : %s", l.key, note)
	}
	r := l.turn(batch)
	ok := r != turnFailed && r != turnWaiting
	l.mu.Lock()
	l.inProgress = false
	if r != turnInFlight {
		l.removeInFlightLocked(batch)
	}
	if r == turnWaiting && !l.closed {
		redeliver := l.filterUnackedLocked(batch)
		if len(redeliver) > 0 {
			l.file = append(redeliver, l.file...)
		}
		l.scheduleRetryLocked(resumeWait)
		if l.restartPending {
			l.restartPending = false
			l.restartLocked()
		}
	} else if !ok && !l.closed {
		if failureDelay := l.requeueLocked(batch); failureDelay > 0 {
			l.scheduleRetryLocked(failureDelay)
		}
	}
	rest := !l.closed && len(l.file) > 0 && (ok || l.restartPending)
	l.restartPending = false
	if rest {
		l.restartLocked()
	}
	l.mu.Unlock()
}
