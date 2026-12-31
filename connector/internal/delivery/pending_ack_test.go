package delivery

// agora#23: Odea serves a message again until its acknowledgement is recorded, so a message already written is never written twice.
// A session left out of a long poll is asked again at its retry, not at the end of the poll.

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"odea/connector/internal/contract"
)

type ackTool struct{ fakeTool }

func (*ackTool) Listening() bool   { return true }
func (*ackTool) AckOnInput() bool  { return true }
func (*ackTool) ReplyFooter() bool { return false }

type enteringDelivery struct {
	fakeDelivery
	entered []string
}

func (e *enteringDelivery) Entered() []string {
	out := e.entered
	e.entered = nil
	return out
}

type v3Call struct {
	pages    []any
	waits    []int
	acks     []string
	ackTaken bool
	onWait   func()
}

func (c *v3Call) call(method, path string, body any, _ time.Duration, _ int64) (any, error) {
	switch path {
	case "/api/v3/connector/wait":
		req, _ := body.(waitRequest)
		c.waits = append(c.waits, req.Wait)
		if c.onWait != nil {
			c.onWait()
		}
		return map[string]any{"sessions": c.pages, "rejected": []any{}}, nil
	case "/api/v3/connector/acks":
		b, _ := encodeJSON(body)
		c.acks = append(c.acks, string(b))
		req, _ := body.(acksRequest)
		var out []any
		for _, a := range req.Acks {
			out = append(out, map[string]any{"session_id": a.SessionID, "taken": c.ackTaken})
		}
		return map[string]any{"acks": out}, nil
	}
	return map[string]any{}, nil
}

func serveDirect(l *Deliverer, s *Served) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.servedList[s.SessionID] = s
	l.order = append(l.order, s.SessionID)
}

func newServed(sid int64, tool string, d contract.Delivery) *Served {
	return &Served{SessionID: sid, Tool: tool, Key: "k", Signal: contract.Signal{Access: "commande"},
		Delivery: d, seenThreads: map[string]bool{}, entries: map[string]string{}, backoff: 1}
}

func TestPendingAckMessageIsNeverWrittenAgain(t *testing.T) {
	for _, name := range []string{"claude-code", "gemini", "cursor-agent", "opencode", "vibe", "grok"} {
		t.Run(name, func(t *testing.T) {
			c := &v3Call{ackTaken: true}
			l := NewDeliverer(rawCall(c.call), []contract.Tool{&ackTool{fakeTool{name: name}}}, fakeMachine{})
			now := 1000.0
			l.Clock = func() float64 { return now }
			f := &enteringDelivery{fakeDelivery: fakeDelivery{alive: true}}
			s := newServed(61, name, f)
			serveDirect(l, s)
			page := []any{map[string]any{"session_id": 61, "items": []any{item(10, 35, "S")}}}

			c.pages = page
			l.OneTurn()
			if len(f.depositedList) != 1 {
				t.Fatalf("first drop-off: %d writes", len(f.depositedList))
			}
			l.OneTurn()
			if len(f.depositedList) != 1 || s.failingNow {
				t.Fatalf("served again before entry: %d writes, failing %v", len(f.depositedList), s.failingNow)
			}
			if s.nextTry != now+EntriesS {
				t.Errorf("next try %v, want the next reading of the entries (%v)", s.nextTry, now+EntriesS)
			}
			f.entered = []string{"10"}
			l.CollectEntries()
			if !s.acking["10"] || s.toAck != "10.0" {
				t.Fatalf("after entry: acking %v, toAck %q", s.acking, s.toAck)
			}
			l.Deposit(s, []json.RawMessage{item(10, 35, "S"), item(12, 35, "S")})
			if len(f.depositedList) != 2 || f.msgs[1] == nil || f.msgs[1].ID != "12" {
				t.Fatalf("read, not acknowledged: writes %v", f.msgs)
			}
			l.SendAcks()
			if len(s.acking) != 0 || len(c.acks) == 0 {
				t.Errorf("after the acknowledgement: acking %v, acks %v", s.acking, c.acks)
			}
			if s.failingNow {
				t.Error("a message picked up then served again is a failure")
			}
		})
	}
}

func TestRefusedAcknowledgementLetsTheMessageGoAgain(t *testing.T) {
	c := &v3Call{ackTaken: false}
	l := NewDeliverer(rawCall(c.call), []contract.Tool{&ackTool{fakeTool{name: "claude-code"}}}, fakeMachine{})
	l.Clock = func() float64 { return 1000 }
	f := &enteringDelivery{fakeDelivery: fakeDelivery{alive: true}}
	s := newServed(61, "claude-code", f)
	serveDirect(l, s)
	l.Deposit(s, []json.RawMessage{item(10, 35, "S")})
	f.entered = []string{"10"}
	l.CollectEntries()
	l.SendAcks()
	if len(s.acking) != 0 {
		t.Fatalf("a refused acknowledgement keeps the message aside forever: %v", s.acking)
	}
}

func TestRealFailureRetryIsNotDelayedByTheLongPoll(t *testing.T) {
	c := &v3Call{}
	o := &ackTool{fakeTool{name: "claude-code"}}
	l := NewDeliverer(rawCall(c.call), []contract.Tool{o}, fakeMachine{})
	now := 1000.0
	l.Clock = func() float64 { return now }
	bad := &enteringDelivery{fakeDelivery: fakeDelivery{alive: true,
		err: contract.NewFailure("delivery unconfirmed: held or refused by session")}}
	good := &enteringDelivery{fakeDelivery: fakeDelivery{alive: true}}
	sb, sg := newServed(61, "claude-code", bad), newServed(62, "claude-code", good)
	serveDirect(l, sb)
	serveDirect(l, sg)

	c.pages = []any{map[string]any{"session_id": 61, "items": []any{item(10, 35, "S")}}}
	l.OneTurn()
	if !sb.failingNow || sb.nextTry != now+1 {
		t.Fatalf("real failure: failing %v, next try %v", sb.failingNow, sb.nextTry)
	}
	c.pages = nil
	l.OneTurn()
	if got := c.waits[len(c.waits)-1]; got != 1 {
		t.Fatalf("long poll while a session waits its retry: wait %v s, want 1", got)
	}
	now += 1
	bad.err = nil
	c.pages = []any{map[string]any{"session_id": 61, "items": []any{item(10, 35, "S"), item(11, 35, "S")}}}
	l.OneTurn()
	var ids []string
	for _, m := range bad.msgs {
		if m != nil {
			ids = append(ids, m.ID)
		}
	}
	if strings.Join(ids, ",") != "10,11" || sb.failingNow {
		t.Fatalf("after the retry: messages %v, failing %v", ids, sb.failingNow)
	}
	if got := c.waits[len(c.waits)-1]; got != WaitS {
		t.Errorf("nothing waiting: wait %v s, want %d", got, WaitS)
	}
	if len(good.depositedList) != 0 {
		t.Errorf("the other session got %d writes", len(good.depositedList))
	}
}

func TestPollWait(t *testing.T) {
	for _, c := range []struct {
		later []float64
		want  int
	}{
		{nil, WaitS},
		{[]float64{100 + 0.2}, 1},
		{[]float64{100 + 4.5, 100 + 60}, 5},
		{[]float64{100 + 90}, WaitS},
	} {
		if got := PollWait(100, c.later); got != c.want {
			t.Errorf("PollWait(100, %v) = %d, want %d", c.later, got, c.want)
		}
	}
}

// The entries loop acknowledges the message while the stream's next poll is
// in flight; Odea answered that poll before the receipt existed, so its page
// still carries the message: it is not written again.
func TestPageOfAPollOlderThanTheAcknowledgementIsNotWrittenAgain(t *testing.T) {
	c := &v3Call{ackTaken: true}
	l := NewDeliverer(rawCall(c.call), []contract.Tool{&ackTool{fakeTool{name: "claude-code"}}}, fakeMachine{})
	now := 1000.0
	l.Clock = func() float64 { return now }
	f := &enteringDelivery{fakeDelivery: fakeDelivery{alive: true}}
	s := newServed(61, "claude-code", f)
	serveDirect(l, s)

	c.pages = []any{map[string]any{"session_id": 61, "items": []any{item(10, 35, "S")}}}
	l.OneTurn()
	if len(f.depositedList) != 1 {
		t.Fatalf("first drop-off: %d writes", len(f.depositedList))
	}
	c.onWait = func() {
		f.entered = []string{"10"}
		if l.CollectEntries() {
			l.SendAcks()
		}
	}
	l.OneTurn()
	if len(f.depositedList) != 1 {
		t.Fatalf("page older than the acknowledgement: %d writes", len(f.depositedList))
	}
	if len(c.acks) == 0 || len(s.acking) != 0 {
		t.Fatalf("acknowledgement not sent or not answered: acks %v, acking %v", c.acks, s.acking)
	}
	c.onWait, c.pages = nil, nil
	now += EntriesS
	l.OneTurn()
	if len(s.acked) != 0 {
		t.Errorf("acknowledgements kept past the next poll: %v", s.acked)
	}
	if s.failingNow {
		t.Error("failing state")
	}
}
