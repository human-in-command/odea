package domain

import (
	"slices"
	"strings"
	"testing"
	"time"

	"odea/shared/apiv3"
)

func TestProjectColorRight(t *testing.T) {
	const target = int64(7)
	for _, c := range []struct {
		name    string
		launch  int64
		allowed bool
	}{
		{"launched in the project", target, true},
		{"launched elsewhere and lent to it", 2, false},
		{"launched elsewhere, only taking part in one of its threads", 3, false},
		{"launched without a project", 0, false},
		{"successor after a handoff, launched in the same project", target, true},
	} {
		ref := ProjectColorRight(c.launch, target, "alpha")
		if (ref == nil) != c.allowed {
			t.Errorf("%s: refusal = %v", c.name, ref)
		}
		if ref != nil && (ref.Code != apiv3.CodeNotLaunchProject || ref.Why == "" || ref.WhatToDo == "") {
			t.Errorf("%s: incomplete refusal %+v", c.name, ref)
		}
	}
}

func TestProjectColorSlotListsNamesForAnUnknownOne(t *testing.T) {
	if slot, ref := ProjectColorSlot("purple"); ref != nil || slot != 16 {
		t.Fatalf("purple = %d, %v", slot, ref)
	}
	for _, name := range []apiv3.ProjectColorName{"white", "gold", "#ff0000", ""} {
		_, ref := ProjectColorSlot(name)
		if ref == nil || !strings.Contains(ref.WhatToDo, "cornflower") || !strings.Contains(ref.WhatToDo, "raspberry") {
			t.Errorf("%q: %v", name, ref)
		}
	}
}

func TestProjectsWearingColor(t *testing.T) {
	merged := int64(1)
	now := time.Now()
	active := string(ProjectStatusActive)
	projects := []Repository{
		{ID: 1, DisplayName: "alpha", Status: active},
		{ID: 2, DisplayName: "team/beta", Status: active},
		{ID: 3, DisplayName: "gamma", Status: active},
		{ID: 4, DisplayName: "old", Status: string(ProjectStatusArchived)},
		{ID: 5, DisplayName: "gone", Status: active, MergedIntoID: &merged, MergedAt: &now},
		{ID: 6, DisplayName: "custom", Status: active},
	}
	registered := []RegisteredProjectColor{
		{Key: "alpha", Slot: 16}, {Key: "beta", Slot: 16}, {Key: "gamma", Slot: 3},
		{Key: "old", Slot: 16}, {Key: "gone", Slot: 16}, {Key: "custom", Slot: 16, Hex: "#123456"},
	}
	if got := ProjectsWearingColor(16, 1, projects, registered); !slices.Equal(got, []string{"team/beta"}) {
		t.Fatalf("wearing = %v", got)
	}
}

func TestProjectColorNamesMatchThePalette(t *testing.T) {
	if names := apiv3.AllProjectColorNames(); len(names) != RepoColorPaletteSize {
		t.Fatalf("%d names for a palette of %d", len(names), RepoColorPaletteSize)
	}
}
