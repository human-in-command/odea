package domain

import (
	"errors"
	"slices"
	"testing"
	"time"
)

func TestJournalKindsAreAClosedList(t *testing.T) {
	t.Parallel()
	if got := len(AdministrationKinds()); got != 20 {
		t.Fatalf("administration kinds = %d, want 20", got)
	}
	seen := map[AuditAction]bool{}
	for _, kind := range AdministrationKinds() {
		actions := kind.AuditActions()
		if len(actions) == 0 {
			t.Errorf("%s has no audit action", kind)
		}
		for _, action := range actions {
			if seen[action] {
				t.Errorf("%s belongs to two kinds", action)
			}
			seen[action] = true
			if back, ok := JournalKindOfAuditAction(action); !ok || back != kind {
				t.Errorf("kind of %s = %s, want %s", action, back, kind)
			}
		}
	}
	for _, other := range []AuditAction{"availability.grant", "tool_account.ended", "invitation.accept"} {
		if _, ok := JournalKindOfAuditAction(other); ok {
			t.Errorf("%s must stay out of the journal", other)
		}
	}
}

func TestPlanJournalSelection(t *testing.T) {
	t.Parallel()
	admin, err := PlanJournalSelection(JournalReader{PlatformAdmin: true}, "")
	if err != nil || !admin.AllOrganizations || !admin.SignIns || !slices.Contains(admin.Actions, AuditActionMachineLink) {
		t.Fatalf("administrator = %+v, %v", admin, err)
	}
	signIns, err := PlanJournalSelection(JournalReader{PlatformAdmin: true}, JournalKindSignIn)
	if err != nil || !signIns.SignIns || len(signIns.Actions) != 0 {
		t.Fatalf("sign-ins only = %+v, %v", signIns, err)
	}
	owner, err := PlanJournalSelection(JournalReader{OwnedOrganizationIDs: []int64{3}}, "")
	if err != nil || owner.AllOrganizations || owner.SignIns || !slices.Equal(owner.OrganizationIDs, []int64{3}) {
		t.Fatalf("owner = %+v, %v", owner, err)
	}
	var refusal *Refusal
	if _, err := PlanJournalSelection(JournalReader{}, ""); !errors.As(err, &refusal) || refusal.HTTPStatus() != 403 {
		t.Errorf("a member must be refused, got %v", err)
	}
	if _, err := PlanJournalSelection(JournalReader{PlatformAdmin: true}, "nothing"); !errors.As(err, &refusal) || refusal.HTTPStatus() != 400 {
		t.Errorf("an unknown kind must be refused, got %v", err)
	}
}

func TestMergeJournalKeepsTheNewestFirst(t *testing.T) {
	t.Parallel()
	start := time.Unix(1_800_000_000, 0)
	got := MergeJournal(
		[]JournalEntry{{ID: 1, At: start}, {ID: 2, At: start.Add(2 * time.Minute)}},
		[]JournalEntry{{ID: 3, At: start.Add(time.Minute)}},
		2,
	)
	if len(got) != 2 || got[0].ID != 2 || got[1].ID != 3 {
		t.Errorf("merged = %+v", got)
	}
}

func TestJournalKeepsRenamesAndOnlyRealSignIns(t *testing.T) {
	t.Parallel()
	if kind, ok := JournalKindOfAuditAction("organization.rename"); !ok || kind != JournalKindOrganizationRenamed {
		t.Errorf("rename kind = %q, %v", kind, ok)
	}
	want := []LoginMethod{LoginMethodCode, LoginMethodPasskey, LoginMethodAccessLink}
	if got := SignInMethods(); !slices.Equal(got, want) {
		t.Errorf("sign-in methods = %v, want %v", got, want)
	}
}
