package domain

import (
	"testing"
	"time"
)

func TestMajorConfirmedPool(t *testing.T) {
	confirmedAt := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	tested := Installation{ID: 1, Tool: "a"}
	unknown := Installation{ID: 2, Tool: "b", UntestedMajor: true}
	confirmed := Installation{ID: 3, Tool: "c", UntestedMajor: true, MajorConfirmedAt: &confirmedAt}
	cases := []struct {
		name       string
		in         []Installation
		confirming bool
		want       []int64
		refused    int64
	}{
		{"unknown major left out", []Installation{unknown, tested, confirmed}, false, []int64{1, 3}, 0},
		{"confirming does not prefer it", []Installation{unknown, tested}, true, []int64{1}, 0},
		{"only it is left", []Installation{unknown}, false, nil, 2},
		{"only it is left, confirmed", []Installation{unknown}, true, []int64{2}, 0},
		{"nothing installed", nil, false, nil, 0},
	}
	for _, tc := range cases {
		pool, refused := MajorConfirmedPool(tc.in, tc.confirming)
		var ids []int64
		for _, inst := range pool {
			ids = append(ids, inst.ID)
		}
		var refusedID int64
		if refused != nil {
			refusedID = refused.ID
		}
		if len(ids) != len(tc.want) || refusedID != tc.refused {
			t.Errorf("%s: pool %v, refused %d", tc.name, ids, refusedID)
			continue
		}
		for i, id := range ids {
			if id != tc.want[i] {
				t.Errorf("%s: pool %v, want %v", tc.name, ids, tc.want)
			}
		}
	}
}

func TestUpdateWithinATestedMajorBlocksNothing(t *testing.T) {
	newer := Installation{Tool: "a", CompatStatus: CompatStatusUntestedNewer}
	if InstallationAwaitsMajorConfirmation(newer) {
		t.Fatal("a newer version of a tested major waits for a confirmation")
	}
}
