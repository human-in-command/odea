package machines

import (
	"strings"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
	machinesports "odea/server/internal/ports/machines"
	"odea/shared/apiv3"
)

func buildInstalledMajorsView(inst machinesports.OverviewInstallationRow) ([]apiv3.InstalledToolMajor, *string, *string, *string) {
	if len(inst.InstalledMajors) < 2 {
		return nil, nil, nil, nil
	}
	var selectedIn string
	if inst.SelectedMajor != nil {
		selectedIn = strings.TrimSpace(*inst.SelectedMajor)
	}
	active, selectedApplied, _ := domain.ResolveActiveInstallationMajor(selectedIn, inst.InstalledMajors)
	if inst.VersionMajor != nil && strings.TrimSpace(*inst.VersionMajor) != "" {
		if m, ok := domain.FindInstalledToolMajor(inst.InstalledMajors, *inst.VersionMajor); ok {
			active = m
		}
	}
	sorted := domain.SortInstalledToolMajors(inst.InstalledMajors)
	out := make([]apiv3.InstalledToolMajor, 0, len(sorted))
	for _, m := range sorted {
		out = append(out, apiv3.InstalledToolMajor{
			Major:            m.Major,
			Version:          m.Version,
			CompatStatus:     apiv3.CompatStatus(m.CompatStatus),
			TestedMinVersion: httpx.NullableStrPtr(m.TestedMinVersion),
			TestedMaxVersion: httpx.NullableStrPtr(m.TestedMaxVersion),
			UntestedMajor:    m.UntestedMajor,
			MajorConfirmedBy: httpx.NullableStrPtr(m.MajorConfirmedBy),
			MajorConfirmedAt: httpx.NullableTimeStr(m.MajorConfirmedAt),
			Active:           m.Major == active.Major,
			ActiveSessions:   m.ActiveSessions,
		})
	}
	if !selectedApplied {
		return out, nil, nil, nil
	}
	return out, inst.SelectedMajor, inst.SelectedMajorBy, httpx.NullableTimeStr(inst.SelectedMajorAt)
}
