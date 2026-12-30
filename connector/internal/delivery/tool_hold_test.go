package delivery

import "testing"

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
