package delivery

import (
	"encoding/json"
	"testing"
	"time"
)

func TestHeldToolIsNeitherSaidNorDeposited(t *testing.T) {
	l := NewDeliverer(nil, nil, nil)
	l.Use = func(tool string) (func(), bool) { return nil, tool != "fake" }
	s := &Served{Tool: "fake"}

	l.say(s, "restored")
	l.depositNormalized(s, []normalizedItem{{msg: Message{ID: "1"}}})

	if !l.held("fake") {
		t.Error("fake must be held")
	}
}

func TestFreeToolIsReleasedAfterTheCheck(t *testing.T) {
	l := NewDeliverer(nil, nil, nil)
	users := 0
	l.Use = func(string) (func(), bool) {
		users++
		return func() { users-- }, true
	}

	if l.held("fake") || users != 0 {
		t.Errorf("users = %d after the check", users)
	}
}

func TestReleasedToolIsAskedAgainAtOnce(t *testing.T) {
	calls := 0
	l := NewDeliverer(func(string, string, any, time.Duration, int64) (json.RawMessage, error) {
		calls++
		return nil, nil
	}, nil, nil)
	l.Clock = func() float64 { return 10 }
	free := false
	l.Use = func(string) (func(), bool) { return func() {}, free }
	l.put(&Served{SessionID: 1, Tool: "fake"})

	if l.OneTurn() || calls != 0 {
		t.Fatalf("held tool asked: %d calls", calls)
	}
	free = true

	if !l.OneTurn() || calls != 1 {
		t.Errorf("released tool not asked at once: %d calls", calls)
	}
}
