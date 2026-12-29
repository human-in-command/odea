package delivery

import (
	"sync"
	"testing"
	"time"

	"odea/connector/internal/contract"
)

type syncEnteringDelivery struct {
	enteringDelivery
	onEntry func()
}

func (d *syncEnteringDelivery) Deliver(text string, msg *contract.DeliveryMessage) error {
	if err := d.fakeDelivery.Deliver(text, msg); err != nil {
		return err
	}
	if msg != nil && msg.ID != "" {
		d.entered = append(d.entered, msg.ID)
		if d.onEntry != nil {
			d.onEntry()
		}
	}
	return nil
}

func (d *syncEnteringDelivery) SetOnEntry(fn func()) {
	d.onEntry = fn
}

func TestOneTurnCollectsSynchronousEntriesBeforeSendAcks(t *testing.T) {
	c := &v3Call{ackTaken: true}
	l := NewDeliverer(rawCall(c.call), []contract.Tool{&ackTool{fakeTool{name: "opencode"}}}, fakeMachine{})
	l.Clock = func() float64 { return 1000.0 }
	f := &syncEnteringDelivery{enteringDelivery: enteringDelivery{fakeDelivery: fakeDelivery{alive: true}}}
	s := newServed(61, "opencode", f)
	serveDirect(l, s)

	c.pages = []any{map[string]any{"session_id": 61, "items": []any{item(10, 35, "S")}}}
	if !l.OneTurn() {
		t.Fatal("OneTurn returned false")
	}
	if len(c.acks) != 1 {
		t.Fatalf("expected immediate ACK at end of OneTurn, got %d ack calls (%v)", len(c.acks), c.acks)
	}
	if len(s.acking) != 0 || s.toAck != "" {
		t.Fatalf("expected cleared pending ack after OneTurn, got acking=%v toAck=%q", s.acking, s.toAck)
	}
}

type asyncAckCall struct {
	mu    sync.Mutex
	acks  []string
	ackCh chan struct{}
}

func (c *asyncAckCall) call(_ string, path string, body any, _ time.Duration, _ int64) (any, error) {
	if path != "/api/v3/connector/acks" {
		return map[string]any{}, nil
	}
	b, _ := encodeJSON(body)
	c.mu.Lock()
	c.acks = append(c.acks, string(b))
	c.mu.Unlock()
	select {
	case c.ackCh <- struct{}{}:
	default:
	}
	req, _ := body.(acksRequest)
	var out []any
	for _, a := range req.Acks {
		out = append(out, map[string]any{"session_id": a.SessionID, "taken": true})
	}
	return map[string]any{"acks": out}, nil
}

type asyncNotifyingDelivery struct {
	fakeDelivery
	mu      sync.Mutex
	entered []string
	onEntry func()
}

func (d *asyncNotifyingDelivery) Entered() []string {
	d.mu.Lock()
	defer d.mu.Unlock()
	out := d.entered
	d.entered = nil
	return out
}

func (d *asyncNotifyingDelivery) SetOnEntry(fn func()) {
	d.mu.Lock()
	d.onEntry = fn
	d.mu.Unlock()
}

func (d *asyncNotifyingDelivery) markEntered(id string) {
	d.mu.Lock()
	d.entered = append(d.entered, id)
	fn := d.onEntry
	d.mu.Unlock()
	if fn != nil {
		fn()
	}
}

func TestEntriesLoopWakesImmediatelyOnNotifyEntered(t *testing.T) {
	c := &asyncAckCall{ackCh: make(chan struct{}, 4)}
	tool := &ackTool{fakeTool{name: "opencode"}}
	l := NewDeliverer(rawCall(c.call), []contract.Tool{tool}, fakeMachine{})
	l.Clock = func() float64 { return 1000.0 }
	d := &asyncNotifyingDelivery{fakeDelivery: fakeDelivery{alive: true}}
	if _, err := l.commitServed(nil, tool, &contract.LocalSession{Tool: "opencode", Key: "k"}, d, contract.Signal{
		Tool: "opencode", SessionID: 61, WithSessionID: true, Key: "k",
	}); err != nil {
		t.Fatalf("commitServed: %v", err)
	}
	s := l.ServedOf(61)
	l.mu.Lock()
	s.entries["10"] = "10.0"
	l.mu.Unlock()

	done := make(chan struct{})
	go func() {
		l.entriesLoop()
		close(done)
	}()
	defer func() {
		l.Stop.Set()
		l.entriesWake.Set()
		<-done
	}()

	start := time.Now()
	d.markEntered("10")

	select {
	case <-c.ackCh:
		if elapsed := time.Since(start); elapsed >= 500*time.Millisecond {
			t.Fatalf("entriesLoop took %v to wake and ACK, expected < 500ms (EntriesS=%.1fs)", elapsed, EntriesS)
		}
	case <-time.After(750 * time.Millisecond):
		t.Fatalf("entriesLoop did not wake before EntriesS ticker")
	}
}
