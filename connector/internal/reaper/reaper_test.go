package reaper

import (
	"slices"
	"testing"
)

func TestRemainingAndTurnEmptyAndNil(t *testing.T) {
	var nilHeirs *Heirs
	if got := nilHeirs.Remaining(); got != nil {
		t.Errorf("nil Remaining() = %v, want nil", got)
	}
	if got := nilHeirs.Turn(); got != 0 {
		t.Errorf("nil Turn() = %d, want 0", got)
	}
	empty := &Heirs{pids: map[int]bool{}, wait: func(int) bool { return true }}
	if got := empty.Remaining(); len(got) != 0 {
		t.Errorf("empty Remaining() = %v, want empty", got)
	}
	if got := empty.Turn(); got != 0 {
		t.Errorf("empty Turn() = %d, want 0", got)
	}
}

func TestTurnPartialReaping(t *testing.T) {
	exited := map[int]bool{11: true, 33: true}
	heirs := &Heirs{
		pids: map[int]bool{11: true, 22: true, 33: true},
		wait: func(pid int) bool { return exited[pid] },
	}
	if got := heirs.Turn(); got != 2 {
		t.Fatalf("Turn() = %d, want 2", got)
	}
	if got := heirs.Remaining(); !slices.Equal(got, []int{22}) {
		t.Fatalf("Remaining() = %v, want [22]", got)
	}
	if got := heirs.Turn(); got != 0 {
		t.Fatalf("second Turn() = %d, want 0", got)
	}
	if got := heirs.Remaining(); !slices.Equal(got, []int{22}) {
		t.Fatalf("Remaining() after second Turn() = %v, want [22]", got)
	}
}

func TestTurnFullReapingAcrossTurns(t *testing.T) {
	exited := map[int]bool{}
	heirs := &Heirs{
		pids: map[int]bool{11: true, 22: true, 33: true},
		wait: func(pid int) bool { return exited[pid] },
	}
	for _, pid := range []int{11, 22, 33} {
		exited[pid] = true
		if got := heirs.Turn(); got != 1 {
			t.Fatalf("Turn() after %d exited = %d, want 1", pid, got)
		}
	}
	if got := heirs.Remaining(); len(got) != 0 {
		t.Fatalf("Remaining() = %v, want empty", got)
	}
	if got := heirs.Turn(); got != 0 {
		t.Fatalf("Turn() with none left = %d, want 0", got)
	}
}
