package domain

import (
	"testing"
	"time"

	"odea/shared/apiv3"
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

func TestResolveActiveInstallationMajor(t *testing.T) {
	major1 := InstalledToolMajor{Major: "1", Version: "1.19.6", CompatStatus: CompatStatusSupported, IsDefault: true}
	v2Untested := InstalledToolMajor{Major: "2", Version: "2.7.0", CompatStatus: CompatStatusUntestedNewer, UntestedMajor: true}
	v2TestedDefault := InstalledToolMajor{Major: "2", Version: "2.7.0", CompatStatus: CompatStatusSupported, IsDefault: true}
	v1NotDefault := InstalledToolMajor{Major: "1", Version: "1.19.6", CompatStatus: CompatStatusSupported}
	v2UntestedDefault := InstalledToolMajor{Major: "2", Version: "2.7.0", CompatStatus: CompatStatusUntestedNewer, UntestedMajor: true, IsDefault: true}

	t.Run("prefers explicit human selection when installed", func(t *testing.T) {
		got, sel, ok := ResolveActiveInstallationMajor("2", []InstalledToolMajor{v2Untested, major1})
		if !ok || !sel || got.Major != "2" {
			t.Fatalf("got (%+v, sel=%v, ok=%v), want major 2 selected", got, sel, ok)
		}
	})

	t.Run("falls back to tested default when selection disappeared", func(t *testing.T) {
		got, sel, ok := ResolveActiveInstallationMajor("3", []InstalledToolMajor{v2Untested, major1})
		if !ok || sel || got.Major != "1" {
			t.Fatalf("got (%+v, sel=%v, ok=%v), want major 1 default", got, sel, ok)
		}
	})

	t.Run("prefers tested major over untested machine default", func(t *testing.T) {
		got, sel, ok := ResolveActiveInstallationMajor("", []InstalledToolMajor{v2UntestedDefault, v1NotDefault})
		if !ok || sel || got.Major != "1" {
			t.Fatalf("got (%+v, sel=%v, ok=%v), want tested major 1", got, sel, ok)
		}
	})

	t.Run("uses machine default when both majors are tested", func(t *testing.T) {
		got, sel, ok := ResolveActiveInstallationMajor("", []InstalledToolMajor{v1NotDefault, v2TestedDefault})
		if !ok || sel || got.Major != "2" {
			t.Fatalf("got (%+v, sel=%v, ok=%v), want default tested major 2", got, sel, ok)
		}
	})
}

func TestCheckSetActiveMajor(t *testing.T) {
	confirmedAt := time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC)
	inst := Installation{
		Tool: "opencode",
		InstalledMajors: []InstalledToolMajor{
			{Major: "1", Version: "1.19.6", CompatStatus: CompatStatusSupported, TestedMinVersion: "1.0.0", TestedMaxVersion: "1.99.99"},
			{Major: "2", Version: "2.7.0", CompatStatus: CompatStatusUntestedNewer, TestedMinVersion: "1.0.0", TestedMaxVersion: "1.99.99", UntestedMajor: true},
		},
	}

	if _, _, ref := CheckSetActiveMajor(inst, "workbox", "9", false); ref == nil || ref.Code != apiv3.CodeInvalidField {
		t.Fatalf("missing major: got %+v, want invalid_field", ref)
	}

	if _, _, ref := CheckSetActiveMajor(inst, "workbox", "2", false); ref == nil || ref.Code != apiv3.CodeUntestedMajorVersion {
		t.Fatalf("unconfirmed untested major: got %+v, want 409 untested_major_version", ref)
	}

	chosen, needsConfirm, ref := CheckSetActiveMajor(inst, "workbox", "2", true)
	if ref != nil || !needsConfirm || chosen.Major != "2" {
		t.Fatalf("confirming untested major: got (%+v, %v, %+v)", chosen, needsConfirm, ref)
	}

	inst.InstalledMajors[1].MajorConfirmedAt = &confirmedAt
	chosen, needsConfirm, ref = CheckSetActiveMajor(inst, "workbox", "2", false)
	if ref != nil || needsConfirm || chosen.Major != "2" {
		t.Fatalf("already confirmed major: got (%+v, %v, %+v)", chosen, needsConfirm, ref)
	}
}

func TestResolveHibernationWakeMajor(t *testing.T) {
	confirmedAt := time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC)
	major1 := InstalledToolMajor{Major: "1", Version: "1.19.6", CompatStatus: CompatStatusSupported, TestedMinVersion: "1.0.0", TestedMaxVersion: "1.99.99"}
	v2Confirmed := InstalledToolMajor{Major: "2", Version: "2.7.0", CompatStatus: CompatStatusUntestedNewer, TestedMinVersion: "1.0.0", TestedMaxVersion: "1.99.99", UntestedMajor: true, MajorConfirmedBy: "alice", MajorConfirmedAt: &confirmedAt}
	v2Unconfirmed := InstalledToolMajor{Major: "2", Version: "2.7.0", CompatStatus: CompatStatusUntestedNewer, TestedMinVersion: "1.0.0", TestedMaxVersion: "1.99.99", UntestedMajor: true}

	t.Run("wakes on session major 1 even when active major switched to 2", func(t *testing.T) {
		inst := Installation{
			Tool: "opencode", Version: "2.7.0", VersionMajor: "2", UntestedMajor: true,
			MajorConfirmedBy: "alice", MajorConfirmedAt: &confirmedAt,
			InstalledMajors: []InstalledToolMajor{major1, v2Confirmed},
		}
		dec, ref := ResolveHibernationWakeMajor("1", true, true, inst, "workbox")
		if ref != nil || dec.Mode != HibernationWakeSameMajor || dec.TargetMajor != "1" || dec.Installation.Version != "1.19.6" {
			t.Fatalf("got (%+v, %+v), want same_major 1", dec, ref)
		}
	})

	t.Run("checks untested confirmation on session major rather than active major", func(t *testing.T) {
		inst := Installation{
			Tool: "opencode", Version: "1.19.6", VersionMajor: "1",
			InstalledMajors: []InstalledToolMajor{major1, v2Unconfirmed},
		}
		_, ref := ResolveHibernationWakeMajor("2", true, true, inst, "workbox")
		if ref == nil || ref.Code != apiv3.CodeUntestedMajorVersion {
			t.Fatalf("got %+v, want untested_major_version on session major 2", ref)
		}
	})

	t.Run("falls back to active major when session major vanished and handoff note exists", func(t *testing.T) {
		inst := Installation{
			Tool: "opencode", Version: "2.7.0", VersionMajor: "2", UntestedMajor: true,
			MajorConfirmedBy: "alice", MajorConfirmedAt: &confirmedAt,
			InstalledMajors: []InstalledToolMajor{v2Confirmed},
		}
		dec, ref := ResolveHibernationWakeMajor("1", true, true, inst, "workbox")
		if ref != nil || dec.Mode != HibernationWakeFallbackFresh || dec.TargetMajor != "2" {
			t.Fatalf("got (%+v, %+v), want fallback_fresh 2", dec, ref)
		}
	})

	t.Run("refuses when session major vanished and no handoff note exists", func(t *testing.T) {
		inst := Installation{
			Tool: "opencode", Version: "2.7.0", VersionMajor: "2", UntestedMajor: true,
			MajorConfirmedBy: "alice", MajorConfirmedAt: &confirmedAt,
			InstalledMajors: []InstalledToolMajor{v2Confirmed},
		}
		_, ref := ResolveHibernationWakeMajor("1", true, false, inst, "workbox")
		if ref == nil || ref.Code != apiv3.CodeToolNotDetected {
			t.Fatalf("got %+v, want tool_not_detected refusal", ref)
		}
	})
}
