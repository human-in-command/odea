package domain

import "testing"

func TestNotesWrittenByOdeaAreNotPredecessorNotes(t *testing.T) {
	t.Parallel()
	for note, want := range map[string]bool{
		"":                       false,
		"  \n ":                  false,
		ExpiredHandoffRescueNote: false,
		EmergencyHandoffNote(UnavailableCauseSuspended): false,
		EmergencyHandoffNote(UnavailableCauseExhausted): false,
		"Phase 2: migrate the queue.":                   true,
	} {
		if got := IsPredecessorHandoffNote(note); got != want {
			t.Errorf("%q: got %v, want %v", note, got, want)
		}
	}
}
