package turnspine

// Acknowledgements are persisted on the conversation (`to_acknowledge`): across a restart no message is lost or delivered twice.

import (
	"fmt"
	"sync"
	"time"

	"odea/connector/internal/contract"
	"odea/connector/internal/deliveries"
)

func RefusalWait(failures int) time.Duration { return backoff(failures, 0, false) }

type Entry struct {
	ID     string
	Thread string
	Text   string
}

const (
	TurnFailed = iota
	TurnEntered
	TurnAbandon
	TurnWaiting
	// Dropped, not requeued nor acknowledged: after a connector restart the unacknowledged messages come back once.
	TurnGaveUp
)

var ResumeWait = 5 * time.Second

// A requested delay is capped at 24h: a wrong header must not sleep a session forever.
func backoff(failures int, retryAfter time.Duration, transient bool) time.Duration {
	if failures < 1 {
		failures = 1
	}
	switch {
	case transient && retryAfter > 0:
		return min(retryAfter, 5*time.Minute)
	case transient:
		return min(5*time.Second<<min(failures-1, 7), 10*time.Minute)
	case retryAfter > 0:
		return min(retryAfter, 24*time.Hour)
	default:
		return min(30*time.Second<<min(failures-1, 5), 10*time.Minute)
	}
}

type AckHooks[C Conv] interface {
	Spine[C]
	ConvFor(key string) C // call with the lock held
	Deliveries() *deliveries.Deliveries
}

// The retry facts travel with the result: one conversation's delay never applies to another.
type BatchResult struct {
	Outcome    int
	RetryAfter time.Duration
	Transient  bool
}

type QueueHooks[C Conv] interface {
	AckHooks[C]
	RunBatch(key string, batch []Entry) BatchResult
	FitBatch(file []Entry) (batch, waits []Entry, note string)
	Pulse(key string) (bool, string, bool)
	DetailText() string
}

type Queue[C Conv] struct {
	hooks QueueHooks[C]
	key   string

	mu sync.Mutex
	// Never a package global: another test's goroutines may still read it while a test swaps it.
	afterFunc      func(time.Duration, func()) *time.Timer
	onEntry        func()
	sid            int64
	file           []Entry
	entered        []string
	acked          map[string]bool // ids acknowledged (ResumeAcks): never given back to the queue, even once Entered() drained them
	handed         []handedEntry
	hands          int
	inProgress     bool
	restartPending bool
	closed         bool
	failures       int
	next           time.Time
}

type handedEntry struct {
	name  string
	at    time.Time
	wait  time.Duration
	batch []Entry
}

type InTurnHandoff interface {
	TakeInTurn(confirmWait time.Duration) (batch []Entry, hand string)
	ConfirmInTurn(hand string)
	ReleaseInTurn(hand string)
}

type MidTurnSteerer interface {
	SteerWaiting(key string) bool
}

func NewQueue[C Conv](h QueueHooks[C], key string) *Queue[C] {
	return &Queue[C]{hooks: h, key: key, afterFunc: time.AfterFunc}
}

func (q *Queue[C]) SetAfterFunc(f func(time.Duration, func()) *time.Timer) {
	q.mu.Lock()
	q.afterFunc = f
	q.mu.Unlock()
}

func (q *Queue[C]) SetOnEntry(fn func()) {
	q.mu.Lock()
	q.onEntry = fn
	hasEntered := len(q.entered) > 0
	q.mu.Unlock()
	if fn != nil && hasEntered {
		fn()
	}
}

func (q *Queue[C]) notifyEntry() {
	q.mu.Lock()
	fn := q.onEntry
	q.mu.Unlock()
	if fn != nil {
		fn()
	}
}

func (q *Queue[C]) SetSID(sid int64) {
	q.mu.Lock()
	q.sid = sid
	q.mu.Unlock()
}

// Call with q.mu held.
func (q *Queue[C]) appendEnteredLocked(id string) {
	if id == "" {
		return
	}
	for _, e := range q.entered {
		if e == id {
			return
		}
	}
	q.entered = append(q.entered, id)
}

func (q *Queue[C]) Deliver(text string, msg *contract.DeliveryMessage) error {
	var id, thread string
	if msg != nil {
		id = msg.ID
		thread = msg.Thread
	}
	if id != "" && AlreadyAcked(q.hooks, q.key, id) {
		q.mu.Lock()
		if q.acked == nil {
			q.acked = map[string]bool{}
		}
		q.acked[id] = true
		q.appendEnteredLocked(id)
		q.mu.Unlock()
		RemoveAck(q.hooks, q.key, id)
		q.notifyEntry()
		return nil
	}
	q.mu.Lock()
	if id != "" && q.acked[id] {
		q.appendEnteredLocked(id)
		q.mu.Unlock()
		q.notifyEntry()
		return nil
	}
	for _, e := range q.file {
		if id != "" && e.ID == id {
			q.mu.Unlock()
			return nil
		}
	}
	for _, e := range q.entered {
		if id != "" && e == id {
			q.mu.Unlock()
			return nil
		}
	}
	q.file = append(q.file, Entry{ID: id, Thread: thread, Text: text})
	q.mu.Unlock()
	if s, ok := q.hooks.(MidTurnSteerer); ok && s.SteerWaiting(q.key) {
		return nil
	}
	q.Restart()
	return nil
}

// Call with q.mu held. A batch out of the queue is not in `file`: it is filtered when it comes back.
func (q *Queue[C]) withoutAcked(batch []Entry) []Entry {
	if len(q.acked) == 0 {
		return batch
	}
	kept := batch[:0:0]
	for _, e := range batch {
		if e.ID == "" || !q.acked[e.ID] {
			kept = append(kept, e)
		}
	}
	return kept
}

func (q *Queue[C]) Restart() { q.hooks.SpineInBackground(q.push) }

func (q *Queue[C]) canPushLocked(now time.Time) bool {
	q.reclaimLocked(now)
	if q.inProgress {
		q.restartPending = true
		return false
	}
	return !q.closed && len(q.file) > 0 && !now.Before(q.next)
}

func (q *Queue[C]) push() {
	q.mu.Lock()
	if !q.canPushLocked(time.Now()) {
		q.mu.Unlock()
		return
	}
	q.mu.Unlock()

	// Keep q.file intact while a turn is busy so TakeInTurn sees queued entries.
	q.hooks.SpineLock()
	busy := TurnBusy(q.hooks, q.hooks.ConvFor(q.key))
	q.hooks.SpineUnlock()
	if busy {
		q.mu.Lock()
		if !q.closed {
			q.afterFunc(ResumeWait, q.push)
		}
		q.mu.Unlock()
		return
	}

	q.mu.Lock()
	if !q.canPushLocked(time.Now()) {
		q.mu.Unlock()
		return
	}
	q.restartPending = false
	batch, waits, note := q.hooks.FitBatch(q.file)
	q.file = waits
	q.inProgress = true
	q.mu.Unlock()
	if note != "" {
		q.hooks.SpineJournal("conversation %s : %s", q.key, note)
	}
	r := q.hooks.RunBatch(q.key, batch)
	ok := r.Outcome != TurnFailed && r.Outcome != TurnWaiting
	q.mu.Lock()
	q.inProgress = false
	// What was acknowledged while the batch was out is not given back to the queue.
	batch = q.withoutAcked(batch)
	enteredAny := false
	if r.Outcome == TurnWaiting && !q.closed {
		q.file = append(batch, q.file...)
		q.afterFunc(ResumeWait, q.push)
		if q.restartPending {
			q.restartPending = false
			q.Restart()
		}
	} else if r.Outcome == TurnGaveUp && !q.closed {
		q.failures, q.next = 0, time.Time{}
	} else if !ok && !q.closed {
		q.file = append(batch, q.file...)
		d := backoff(q.failures+1, r.RetryAfter, r.Transient)
		q.failures++
		q.next = time.Now().Add(d)
		q.afterFunc(d, q.push)
	} else if r.Outcome == TurnEntered {
		q.failures, q.next = 0, time.Time{}
		for _, e := range batch {
			if e.ID != "" {
				q.appendEnteredLocked(e.ID)
				enteredAny = true
			}
		}
	}
	rest := len(q.file) > 0 && ok
	q.mu.Unlock()
	if enteredAny {
		q.notifyEntry()
	}
	if rest {
		q.Restart()
	}
}

func (q *Queue[C]) ResumeAcks() {
	h := q.hooks
	h.SpineLock()
	c := h.ConvFor(q.key)
	ids := append([]string(nil), c.SpineAcks()...)
	if len(ids) > 0 {
		c.SetSpineAcks(nil)
	}
	h.SpineUnlock()
	if len(ids) == 0 {
		return
	}
	h.SpinePersist()
	taken := map[string]bool{}
	enteredAny := false
	q.mu.Lock()
	for _, id := range ids {
		if id == "" || taken[id] {
			continue
		}
		taken[id] = true
		q.appendEnteredLocked(id)
		enteredAny = true
		if q.acked == nil {
			q.acked = map[string]bool{}
		}
		q.acked[id] = true
	}
	if len(taken) > 0 {
		for i := range q.handed {
			q.handed[i].batch = q.withoutAcked(q.handed[i].batch)
		}
		rest := q.file[:0]
		for _, e := range q.file {
			if e.ID != "" && taken[e.ID] {
				continue
			}
			rest = append(rest, e)
		}
		q.file = rest
	}
	q.mu.Unlock()
	if enteredAny {
		q.notifyEntry()
	}
}

// Batches not confirmed within confirmWait go back at the head of the queue on the next push.
func (q *Queue[C]) TakeInTurn(confirmWait time.Duration) ([]Entry, string) {
	q.mu.Lock()
	q.reclaimLocked(time.Now())
	if q.closed || len(q.file) == 0 {
		q.mu.Unlock()
		return nil, ""
	}
	batch, rest, note := q.hooks.FitBatch(q.file)
	q.file = rest
	q.hands++
	hand := fmt.Sprintf("%d-%d-%s", time.Now().UnixNano(), q.hands, handNonce())
	q.handed = append(q.handed, handedEntry{name: hand, at: time.Now(), wait: confirmWait, batch: batch})
	af := q.afterFunc
	q.mu.Unlock()
	af(confirmWait, q.push)
	if note != "" {
		q.hooks.SpineJournal("conversation %s : %s", q.key, note)
	}
	return batch, hand
}

// A batch already taken back is ignored: it goes out again.
func (q *Queue[C]) ConfirmInTurn(hand string) {
	q.mu.Lock()
	n := -1
	for i, h := range q.handed {
		if h.name == hand {
			n = i
		}
	}
	if n < 0 {
		q.mu.Unlock()
		return
	}
	batch := q.handed[n].batch
	q.handed = append(q.handed[:n], q.handed[n+1:]...)
	enteredAny := false
	for _, e := range batch {
		if e.ID != "" {
			q.appendEnteredLocked(e.ID)
			enteredAny = true
		}
	}
	q.mu.Unlock()
	if enteredAny {
		q.notifyEntry()
	}
	q.hooks.SpineJournal("conversation %s: %d message(s) delivered during the turn (mid-turn hook)", q.key, len(batch))
}

// A restart may have lost the hand: the record already shows the message entered.
func (q *Queue[C]) DropSeen(seen map[string]bool) []string {
	q.mu.Lock()
	defer q.mu.Unlock()
	var ids []string
	rest := q.file[:0:0]
	for _, e := range q.file {
		if e.ID != "" && seen[e.ID] {
			ids = append(ids, e.ID)
			continue
		}
		rest = append(rest, e)
	}
	q.file = rest
	return ids
}

func (q *Queue[C]) ReleaseInTurn(hand string) {
	q.mu.Lock()
	for i, h := range q.handed {
		if h.name == hand {
			q.file = append(append([]Entry(nil), q.withoutAcked(h.batch)...), q.file...)
			q.handed = append(q.handed[:i], q.handed[i+1:]...)
			q.mu.Unlock()
			q.Restart()
			return
		}
	}
	q.mu.Unlock()
}

func (q *Queue[C]) reclaimLocked(now time.Time) {
	var waiting []handedEntry
	var back []Entry
	for _, h := range q.handed {
		if now.Sub(h.at) >= h.wait {
			back = append(back, q.withoutAcked(h.batch)...)
		} else {
			waiting = append(waiting, h)
		}
	}
	q.handed = waiting
	if len(back) > 0 {
		q.file = append(back, q.file...)
	}
}

func (q *Queue[C]) InProgress() bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	return q.inProgress
}

func (q *Queue[C]) Pending() int {
	q.mu.Lock()
	defer q.mu.Unlock()
	return len(q.file)
}

func (q *Queue[C]) Entered() []string {
	q.mu.Lock()
	defer q.mu.Unlock()
	out := q.entered
	q.entered = nil
	return out
}

func (q *Queue[C]) Pulse() (bool, string, bool) { return q.hooks.Pulse(q.key) }

func (q *Queue[C]) Refresh(sig contract.Signal) {
	if sig.WithSessionID {
		q.mu.Lock()
		q.sid = sig.SessionID
		q.mu.Unlock()
	}
}

func (q *Queue[C]) Detail() string { return q.hooks.DetailText() }

func (q *Queue[C]) SessionID() int64 {
	q.mu.Lock()
	defer q.mu.Unlock()
	return q.sid
}

func (q *Queue[C]) Close() error {
	q.mu.Lock()
	q.closed = true
	q.mu.Unlock()
	q.hooks.Deliveries().Forget(q.key, q)
	return nil
}
