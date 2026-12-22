package domain

import "testing"

func TestThreadReadLevelsClosedList(t *testing.T) {
	t.Parallel()
	for _, l := range AllThreadReadLevels() {
		if !l.Valid() {
			t.Errorf("level %q invalid", l)
		}
	}
	if ThreadReadLevel("").Valid() || ThreadReadLevel("reader").Valid() {
		t.Error("unknown levels must be invalid")
	}
	if NoThreadReadAccess().Level != ThreadReadNone {
		t.Error("no access must be level none")
	}
}

func TestThreadReadAccessFreeIsNotParticipant(t *testing.T) {
	t.Parallel()
	free := ThreadReadAccess{Level: ThreadReadFree}
	if free.ReadsContent() || free.CanReadMessage(1) || free.CanReadMessage(1<<40) {
		t.Fatal("a free thread not joined must not give its content")
	}
	if NoThreadReadAccess().ReadsContent() || NoThreadReadAccess().CanReadMessage(1) {
		t.Fatal("no access must not give content")
	}
}

func TestThreadReadAccessParticipantReadsFromItsReadingPoint(t *testing.T) {
	t.Parallel()
	p := ThreadReadAccess{Level: ThreadReadParticipant, ReadsFrom: 100}
	if !p.ReadsContent() || p.CanReadMessage(99) || !p.CanReadMessage(100) || !p.CanReadMessage(101) {
		t.Fatalf("participant from 100: %+v", p)
	}
	whole := ThreadReadAccess{Level: ThreadReadParticipant}
	if !whole.CanReadMessage(1) {
		t.Fatal("a participant without reading point reads the whole thread")
	}
}
