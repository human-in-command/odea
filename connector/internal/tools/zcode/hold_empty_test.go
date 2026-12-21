package zcode

import (
	"encoding/json"
	"os"
	"testing"
)

func TestEmptyTurnDetection(t *testing.T) {
	cases := []struct {
		name    string
		payload json.RawMessage
		empty   bool
	}{
		{"no response field", json.RawMessage(`{}`), false},
		{"text produced", json.RawMessage(`{"response": "OK", "tokenCount": 0}`), false},
		{"empty, tokens used", json.RawMessage(`{"response": "", "tokenCount": 120}`), false},
		{"empty, zero tokens", json.RawMessage(`{"response": "", "tokenCount": 0}`), true},
		{"blank, no usage field", json.RawMessage(`{"response": "  \n"}`), true},
		{"null response, zero usage", json.RawMessage(`{"response": null, "tokenCount": 0}`), true},
	}
	for _, c := range cases {
		if got := emptyTurn(c.payload); got != c.empty {
			t.Errorf("%s: emptyTurn = %v, want %v", c.name, got, c.empty)
		}
	}
}

// A turn that ends with no assistant output and zero usage is a failure: the
// messages go back to the box and are never marked as picked up.
func TestHoldEmptyTurnIsNotSuccess(t *testing.T) {
	fake := newFakeEngine()
	fake.completedPayload = json.RawMessage(`{"response": "", "tokenCount": 0}`)
	z, l, r := holdBench(t, fake)
	j := &testJournal{}
	z.Journal = j.write
	depositMessage(t, l.unread, "hello")
	z.handleHold(r, l)
	if n := account(l.unread); n != 1 {
		t.Fatalf("message must return to unread, got %d", n)
	}
	if read, _ := os.ReadDir(l.read); len(read) != 0 {
		t.Fatalf("empty turn must not mark the message read: %d", len(read))
	}
	if r.Turns != 0 {
		t.Fatalf("empty turn must not count as a delivered turn: %d", r.Turns)
	}
	if j.with("empty turn") != 1 || j.with("tour rendu") != 0 {
		t.Fatalf("empty turn must be logged as a failure: %v", j.lines)
	}
}

func TestHoldTurnWithOutputIsSuccess(t *testing.T) {
	fake := newFakeEngine()
	fake.completedPayload = json.RawMessage(`{"response": "done", "tokenCount": 42}`)
	z, l, r := holdBench(t, fake)
	depositMessage(t, l.unread, "hello")
	z.handleHold(r, l)
	if account(l.unread) != 0 || r.Turns != 1 {
		t.Fatalf("turn with output must succeed: unread=%d turns=%d", account(l.unread), r.Turns)
	}
}
