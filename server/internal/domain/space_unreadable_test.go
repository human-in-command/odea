package domain

import "testing"

// An unreadable project never shows more than a readable one would.
func TestSpaceSetUnreadableHiddenUnderAnyFilter(t *testing.T) {
	unreadable := SpaceSet{Unreadable: true}
	if SpaceSetVisible(unreadable, "work") {
		t.Fatal("an unreadable set is visible under the work filter")
	}
	if !SpaceSetVisible(unreadable, SpaceKeyAll) || !SpaceSetVisible(unreadable, "") {
		t.Fatal("an unreadable set is hidden in the unfiltered list")
	}
}

func TestTeamSpaceVisibleHidesTeamWithUnreadableThread(t *testing.T) {
	threads := []SpaceSet{{Unreadable: true}}
	if TeamSpaceVisible(threads, nil, "work") {
		t.Fatal("a team with only an unreadable thread is visible under the work filter")
	}
	if !TeamSpaceVisible(threads, nil, SpaceKeyAll) {
		t.Fatal("a team with an unreadable thread is hidden in the unfiltered list")
	}
}
