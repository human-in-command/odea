package machines

import (
	"testing"
	"time"

	"odea/server/internal/domain"
	machinesports "odea/server/internal/ports/machines"
)

func TestBuildInstalledMajorsView(t *testing.T) {
	now := time.Date(2026, 3, 2, 12, 0, 0, 0, time.UTC)

	t.Run("omitted when fewer than two majors are installed", func(t *testing.T) {
		row := machinesports.OverviewInstallationRow{
			ID:           1,
			Tool:         "tool-a",
			VersionMajor: new("1"),
			InstalledMajors: []domain.InstalledToolMajor{
				{Major: "1", Version: "1.19.6", CompatStatus: domain.CompatStatusSupported, IsDefault: true},
			},
		}
		majors, sel, selBy, selAt := buildInstalledMajorsView(row)
		if majors != nil || sel != nil || selBy != nil || selAt != nil {
			t.Fatalf("expected nil fields for single major, got majors=%+v sel=%v", majors, sel)
		}
	})

	t.Run("sorted with single active flag, session counts, and selection trace when two majors coexist", func(t *testing.T) {
		row := machinesports.OverviewInstallationRow{
			ID:              1,
			Tool:            "tool-a",
			VersionMajor:    new("2"),
			SelectedMajor:   new("2"),
			SelectedMajorBy: new("alice"),
			SelectedMajorAt: &now,
			InstalledMajors: []domain.InstalledToolMajor{
				{Major: "2", Version: "2.7.0", CompatStatus: domain.CompatStatusUntestedNewer, UntestedMajor: true, MajorConfirmedBy: "alice", MajorConfirmedAt: &now, ActiveSessions: 1},
				{Major: "1", Version: "1.19.6", CompatStatus: domain.CompatStatusSupported, IsDefault: true, ActiveSessions: 3},
			},
		}
		majors, sel, selBy, selAt := buildInstalledMajorsView(row)
		if len(majors) != 2 {
			t.Fatalf("len=%d, want 2", len(majors))
		}
		if majors[0].Major != "1" || majors[0].Active || majors[0].ActiveSessions != 3 {
			t.Fatalf("majors[0]=%+v, want major 1 inactive with 3 sessions", majors[0])
		}
		if majors[1].Major != "2" || !majors[1].Active || majors[1].ActiveSessions != 1 {
			t.Fatalf("majors[1]=%+v, want major 2 active with 1 session", majors[1])
		}
		if sel == nil || *sel != "2" || selBy == nil || *selBy != "alice" || selAt == nil {
			t.Fatalf("selection trace missing: sel=%v selBy=%v selAt=%v", sel, selBy, selAt)
		}
	})

	t.Run("leaves selected_major nil when machine default applies", func(t *testing.T) {
		row := machinesports.OverviewInstallationRow{
			ID:           1,
			Tool:         "tool-a",
			VersionMajor: new("1"),
			InstalledMajors: []domain.InstalledToolMajor{
				{Major: "1", Version: "1.19.6", CompatStatus: domain.CompatStatusSupported, IsDefault: true},
				{Major: "2", Version: "2.7.0", CompatStatus: domain.CompatStatusUntestedNewer, UntestedMajor: true},
			},
		}
		majors, sel, selBy, selAt := buildInstalledMajorsView(row)
		if len(majors) != 2 || !majors[0].Active || majors[1].Active {
			t.Fatalf("majors=%+v, want major 1 active", majors)
		}
		if sel != nil || selBy != nil || selAt != nil {
			t.Fatalf("expected nil selection for default choice, got %v %v %v", sel, selBy, selAt)
		}
	})
}
