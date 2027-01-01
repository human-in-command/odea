package domain

import (
	"testing"
	"time"
)

func TestStructureVersionValidation(t *testing.T) {
	moment := time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name          string
		version       StructureVersion
		lastValidated int
		state         StructureVersionState
		allowed       bool
	}{
		{"first draft", StructureVersion{Number: 1}, 0, StructureVersionDraft, true},
		{"draft after the last validated", StructureVersion{Number: 4}, 2, StructureVersionDraft, true},
		{"draft passed by a validated one", StructureVersion{Number: 2}, 4, StructureVersionDraft, false},
		{"already validated", StructureVersion{Number: 4, ValidatedAt: &moment}, 2, StructureVersionValidated, false},
	} {
		if state := tc.version.State(); state != tc.state {
			t.Errorf("%s: state = %q, want %q", tc.name, state, tc.state)
		}
		if allowed := tc.version.CanBeValidated(tc.lastValidated); allowed != tc.allowed {
			t.Errorf("%s: can be validated = %v, want %v", tc.name, allowed, tc.allowed)
		}
	}
}

func TestCrewFollowsTheLastValidatedVersion(t *testing.T) {
	crew := Crew{Version: 3}
	if followed := crew.FollowedVersion(0); followed != 3 {
		t.Errorf("without a validated version: follows %d, want the one it started on", followed)
	}
	if followed := crew.FollowedVersion(5); followed != 5 {
		t.Errorf("with version 5 validated: follows %d", followed)
	}
}
