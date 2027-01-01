package claude

import (
	"path/filepath"
	"reflect"
	"testing"

	"odea/connector/internal/contract"
)

func TestInputsAtTurnEnd(t *testing.T) {
	b := newBench(t)
	key := "cse_270EnTrEe"
	b.known("job1", key, t.TempDir())
	l := b.delivery(key, filepath.Join(t.TempDir(), "morte.sock"))
	if err := l.Deliver("premier", &contract.DeliveryMessage{ID: "42"}); err != nil {
		t.Fatal(err)
	}
	if e := l.Entered(); len(e) != 0 {
		t.Fatalf("en attente, déjà entré : %v", e)
	}
	if _, _, ok := l.CurrentTurn(); ok {
		t.Fatal("tour en cours avant tout réveil")
	}
	b.c.drive(l)
	if _, _, ok := l.CurrentTurn(); !ok {
		t.Fatal("tour de reprise vivant non vu")
	}
	if err := l.Deliver("second", &contract.DeliveryMessage{ID: "43"}); err != nil {
		t.Fatal(err)
	}
	b.c.drive(l)
	if e := l.Entered(); len(e) != 0 {
		t.Fatalf("pendant le tour, déjà entré : %v", e)
	}
	b.finish(b.last(), true)
	b.c.drive(l)
	if e := l.Entered(); !reflect.DeepEqual(e, []string{"42"}) {
		t.Fatalf("fin du tour 1 : %v, attendu [42]", e)
	}
	b.finish(b.last(), false)
	b.c.drive(l)
	if e := l.Entered(); len(e) != 0 {
		t.Fatalf("tour en échec, entré quand même : %v", e)
	}
}

func TestClaudeDeliverySetOnEntryWakesOnDirectAndQueuedEntry(t *testing.T) {
	b := newBench(t)
	key := "cse_onentry1"
	b.known("job-oe", key, t.TempDir())
	l := b.delivery(key, filepath.Join(t.TempDir(), "morte.sock"))
	b.c.deliveries.Keep(key, l)
	defer l.Close()

	calls := 0
	l.SetOnEntry(func() { calls++ })
	if calls != 0 {
		t.Fatalf("unexpected initial callback: %d", calls)
	}

	l.noteDelivered("direct-1", true)
	if calls != 1 {
		t.Fatalf("expected direct noteDelivered to wake onEntry, got %d", calls)
	}
	l.noteDelivered("queued-1", false)
	if calls != 1 {
		t.Fatalf("expected non-direct noteDelivered not to wake onEntry, got %d", calls)
	}
	b.c.noteEntered(key, []string{"1700000000-0001-agora-queued-1.msg"})
	if calls != 2 {
		t.Fatalf("expected noteEntered to wake onEntry, got %d", calls)
	}

	calls2 := 0
	l.SetOnEntry(func() { calls2++ })
	if calls2 != 1 {
		t.Fatalf("expected SetOnEntry to fire for buffered entries, got %d", calls2)
	}
}
