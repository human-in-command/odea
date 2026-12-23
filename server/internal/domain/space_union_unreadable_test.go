package domain

import "testing"

// An unreadable project outweighs an unclassified one, and AllSpaces stays visible everywhere.
func TestThreadSpaceSetKeepsUnreadableHidden(t *testing.T) {
	got := ThreadSpaceSet([]SpaceSet{{Keys: []string{}}, {Unreadable: true}})
	if SpaceSetVisible(got, "work") || !SpaceSetVisible(got, SpaceKeyAll) {
		t.Fatalf("a thread with an unreadable project = %+v, want hidden under a filter", got)
	}
	all := ThreadSpaceSet([]SpaceSet{{AllSpaces: true}, {Unreadable: true}})
	if !SpaceSetVisible(all, "work") {
		t.Fatalf("a thread with AllSpaces = %+v, want visible under any filter", all)
	}
}

func TestForeignSessionSpaceSetKeepsUnreadableHidden(t *testing.T) {
	got := ForeignSessionSpaceSet([]SpaceSet{{Keys: []string{}}, {Unreadable: true}})
	if SpaceSetVisible(got, "work") {
		t.Fatalf("a foreign session with an unreadable affiliation = %+v, want hidden under a filter", got)
	}
	all := ForeignSessionSpaceSet([]SpaceSet{{Unreadable: true}, {AllSpaces: true}})
	if !SpaceSetVisible(all, "work") {
		t.Fatalf("a foreign session with AllSpaces = %+v, want visible under any filter", all)
	}
}
