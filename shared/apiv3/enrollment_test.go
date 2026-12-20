package apiv3

import (
	"encoding/json"
	"testing"
)

func TestEnrollmentClosedLists(t *testing.T) {
	t.Parallel()

	for _, k := range AllEnrollmentKinds() {
		if !k.Valid() {
			t.Fatalf("AllEnrollmentKinds entry %q failed Valid()", k)
		}
	}
	if EnrollmentKind("other").Valid() {
		t.Fatal("unknown EnrollmentKind reported valid")
	}

	for _, s := range AllEnrollRepoStates() {
		if !s.Valid() {
			t.Fatalf("AllEnrollRepoStates entry %q failed Valid()", s)
		}
	}
	if !EnrollRepoState("retired").Valid() || EnrollRepoState("missing").Valid() {
		t.Fatal("unexpected EnrollRepoState.Valid result")
	}
}

func TestEnrollmentClosedListsPreserveUnknownOnUnmarshal(t *testing.T) {
	t.Parallel()

	var enroll EnrollResponse
	if err := json.Unmarshal([]byte(`{"kind":"future_kind","interval":5}`), &enroll); err != nil {
		t.Fatalf("unexpected error decoding unknown EnrollmentKind: %v", err)
	}
	if enroll.Kind != EnrollmentKind("future_kind") {
		t.Fatalf("Kind = %q, want %q", enroll.Kind, "future_kind")
	}

	var verify InstallationVerifyResponse
	if err := json.Unmarshal([]byte(`{"state":"future_state"}`), &verify); err != nil {
		t.Fatalf("unexpected error decoding unknown EnrollRepoState: %v", err)
	}
	if verify.State != EnrollRepoState("future_state") {
		t.Fatalf("State = %q, want %q", verify.State, "future_state")
	}
}
