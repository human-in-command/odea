package ui

import (
	"slices"
	"testing"

	"odea/server/internal/domain"
)

func TestHandoffCodesListOnlyTheOtherCodesOnce(t *testing.T) {
	t.Parallel()
	build := &overviewSessionBuild{
		fold:     domain.FoldResult{Root: map[int64]int64{5: 1}, Folded: map[int64][]int64{5: {1, 2, 3, 4}}},
		codeByID: map[int64]string{1: "older", 2: "older", 3: "kept1", 4: "kept1", 5: "kept1"},
	}
	_, codes, _ := build.sessionChainFields(overviewSessRow{id: 5, code: "kept1"}, true)
	if !slices.Equal(codes, []string{"older"}) {
		t.Fatalf("handoff_codes = %v, want the former code alone, once", codes)
	}
}
