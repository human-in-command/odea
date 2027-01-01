package turnspine

// Counts as received only once the turn's own record shows it; a handed message not seen goes back to the queue at the turn's end.
// Only the transport differs per tool (RPC on a relay socket for Pi, HTTP for OpenCode): SteerPort.
// Handed-but-unseen messages are persisted with the turn: a restarted connector never sends them twice.

import (
	"regexp"
	"sync"
	"time"
)

type SteerPort interface {
	Send(hand, text string) bool
	// The text may be anyone's: only HandBook.Credit says which markers count.
	Markers() []HandSeen
}

type Steered struct {
	Key string
	IDs []string
}

// The only authority on what a turn has received: a marker counts only when its hand is in the book.
// The message ids are the ones recorded here, never the text's.
type HandBook struct {
	mu      sync.Mutex
	pending map[string]*Steered
	entered map[string]*Steered
}

func NewHandBook() *HandBook {
	return &HandBook{pending: map[string]*Steered{}, entered: map[string]*Steered{}}
}

type Hands struct {
	Steered map[string][]string
	Entered map[string][]string
}

func HandsOf(ev *Persisted) Hands {
	if ev == nil {
		return Hands{}
	}
	return Hands{Steered: copyHands(ev.Steered), Entered: copyHands(ev.Entered)}
}

func copyHands(in map[string][]string) map[string][]string {
	if len(in) == 0 {
		return nil
	}
	out := make(map[string][]string, len(in))
	for h, ids := range in {
		out[h] = append([]string(nil), ids...)
	}
	return out
}

func (b *HandBook) Credit(seen []HandSeen) (hands, ids map[string]bool) {
	hands, ids = map[string]bool{}, map[string]bool{}
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, m := range seen {
		s := b.pending[m.Hand]
		if s == nil {
			s = b.entered[m.Hand]
		}
		if s == nil {
			continue
		}
		hands[m.Hand] = true
		for _, id := range s.IDs {
			ids[id] = true
		}
	}
	return hands, ids
}

func (b *HandBook) Add(hand string, s *Steered) {
	b.mu.Lock()
	b.pending[hand] = s
	b.mu.Unlock()
}

func (b *HandBook) Remove(hand string) *Steered {
	b.mu.Lock()
	defer b.mu.Unlock()
	s := b.pending[hand]
	delete(b.pending, hand)
	return s
}

func (b *HandBook) MarkEntered(hand string, s *Steered) {
	b.mu.Lock()
	b.entered[hand] = s
	b.mu.Unlock()
}

func (b *HandBook) TakeAll() map[string]*Steered {
	b.mu.Lock()
	defer b.mu.Unlock()
	out := b.pending
	b.pending = map[string]*Steered{}
	return out
}

func (b *HandBook) IDs() map[string]bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	out := map[string]bool{}
	for _, s := range b.pending {
		for _, id := range s.IDs {
			out[id] = true
		}
	}
	return out
}

func (b *HandBook) EnteredIDs() map[string]bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	out := map[string]bool{}
	for _, s := range b.entered {
		for _, id := range s.IDs {
			out[id] = true
		}
	}
	return out
}

func (b *HandBook) Restore(key string, h Hands) {
	b.mu.Lock()
	for hand, ids := range h.Steered {
		b.pending[hand] = &Steered{Key: key, IDs: append([]string(nil), ids...)}
	}
	for hand, ids := range h.Entered {
		if _, stillPending := b.pending[hand]; stillPending {
			continue // stopped before it was settled: the end of the turn settles it
		}
		b.entered[hand] = &Steered{Key: key, IDs: append([]string(nil), ids...)}
	}
	b.mu.Unlock()
}

var MarkerIDRe = regexp.MustCompile(`^[0-9A-Za-z_.-]+$`)

type SteerSpec struct {
	Header      func(name string) string
	Text        func(hand, header string, ids, texts []string) string
	MarkerID    *regexp.Regexp
	ConfirmWait time.Duration
}

func SteerWaiting[C BaseConv](c *Core[C], key string, port SteerPort, book *HandBook, spec SteerSpec) bool {
	q, ok := c.Queues.ByKey(key).(InTurnHandoff)
	if !ok {
		return false
	}
	if qq, ok := q.(*Queue[C]); ok {
		// A restart may have lost the queue's hand: the record shows it entered, so it is never sent again.
		if _, seen := book.Credit(port.Markers()); len(seen) > 0 {
			if ids := qq.DropSeen(seen); len(ids) > 0 {
				Acknowledge(c, key, ids)
			}
		}
		if held := book.IDs(); len(held) > 0 {
			qq.DropSeen(held)
		}
		if done := book.EnteredIDs(); len(done) > 0 {
			if ids := qq.DropSeen(done); len(ids) > 0 {
				Acknowledge(c, key, ids)
			}
		}
	}
	batch, hand := q.TakeInTurn(spec.ConfirmWait)
	if len(batch) == 0 {
		return true
	}
	c.Mu.Lock()
	name := c.ConvFor(key).SpineCode()
	c.Mu.Unlock()
	if name == "" {
		name = c.Tool
	}
	var ids, texts []string
	for _, e := range batch {
		if e.ID != "" && spec.MarkerID.MatchString(e.ID) {
			ids = append(ids, e.ID)
		}
		texts = append(texts, e.Text)
	}
	book.Add(hand, &Steered{Key: key, IDs: ids})
	RecordSteered(c, key, hand, ids) // persisted before it is sent
	if !port.Send(hand, spec.Text(hand, spec.Header(name), ids, texts)) {
		book.Remove(hand)
		RecordSteered(c, key, hand, nil)
		q.ReleaseInTurn(hand)
		return false
	}
	c.SpineJournal("conversation %s: %d message(s) steered into the running turn (hand %s)", key, len(batch), hand)
	return true
}

func ConfirmHand[C BaseConv](c *Core[C], book *HandBook, hand string) {
	if s := book.Remove(hand); s != nil {
		HandEntered(c, book, s, hand)
	}
}

// Persisted first: a restarted connector never delivers these messages again.
func HandEntered[C BaseConv](c *Core[C], book *HandBook, s *Steered, hand string) {
	book.MarkEntered(hand, s)
	RecordEntered(c, s.Key, hand, s.IDs) // kept: a restart still knows these messages entered
	Acknowledge(c, s.Key, s.IDs)
	RecordSteered(c, s.Key, hand, nil)
	if q, ok := c.Queues.ByKey(s.Key).(InTurnHandoff); ok {
		q.ConfirmInTurn(hand)
	}
}

// The record is read before anything is sent again: no duplicate.
func FinishSteers[C BaseConv](c *Core[C], book *HandBook, port SteerPort) {
	pending := book.TakeAll()
	if len(pending) == 0 {
		return
	}
	// An incomplete record decides nothing: the model may have received the messages, and giving the batch back would show them twice.
	// Duplicates are worse than a late redelivery.
	if cp, ok := port.(interface{ Complete() bool }); ok && !cp.Complete() {
		return
	}
	seen := map[string]bool{}
	for _, m := range port.Markers() {
		if _, held := pending[m.Hand]; held {
			seen[m.Hand] = true
		}
	}
	for hand, s := range pending {
		if seen[hand] {
			HandEntered(c, book, s, hand)
			continue
		}
		RecordSteered(c, s.Key, hand, nil)
		if q, ok := c.Queues.ByKey(s.Key).(InTurnHandoff); ok {
			q.ReleaseInTurn(hand)
		}
	}
}

func RecordEntered[C BaseConv](c *Core[C], key, hand string, ids []string) {
	c.Mu.Lock()
	cv, ok := c.Convs[key]
	var ev *Persisted
	if ok {
		ev = cv.SpinePersisted()
	}
	if ev == nil {
		c.Mu.Unlock()
		return
	}
	if ev.Entered == nil {
		ev.Entered = map[string][]string{}
	}
	ev.Entered[hand] = append([]string(nil), ids...)
	c.Mu.Unlock()
	c.SpinePersist()
}

// Nil ids mean the hand is settled and out of the record.
func RecordSteered[C BaseConv](c *Core[C], key, hand string, ids []string) {
	c.Mu.Lock()
	cv, ok := c.Convs[key]
	var ev *Persisted
	if ok {
		ev = cv.SpinePersisted()
	}
	if ev == nil {
		c.Mu.Unlock()
		return
	}
	if ids == nil {
		if _, held := ev.Steered[hand]; !held {
			c.Mu.Unlock()
			return
		}
		delete(ev.Steered, hand)
		if len(ev.Steered) == 0 {
			ev.Steered = nil
		}
	} else {
		if ev.Steered == nil {
			ev.Steered = map[string][]string{}
		}
		ev.Steered[hand] = append([]string(nil), ids...)
	}
	c.Mu.Unlock()
	c.SpinePersist()
}
