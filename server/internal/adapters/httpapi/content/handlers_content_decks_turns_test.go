package content

import "testing"

func TestDeckFiledStates(t *testing.T) {
	t.Parallel()
	states := map[int64]deckHumanState{
		1: {State: "filed"},
		2: {State: "open"},
		3: {State: "new"},
	}
	filed := deckFiledStates(states)
	if !filed[1] || filed[2] || filed[3] || filed[4] {
		t.Fatalf("deckFiledStates = %v, want only deck 1 filed", filed)
	}
	if got := deckFiledStates(nil); len(got) != 0 {
		t.Fatalf("deckFiledStates(nil) = %v, want empty", got)
	}
}
