package connector

import (
	"odea/connector/internal/contract"
	"odea/shared/apiv3"
	"odea/shared/toolcompat"
)

func applyTestedRange(entry *DeclarationInstallation, comp *contract.Compatibility) {
	if comp == nil || (comp.TestedRange.Min == "" && comp.TestedRange.Max == "") {
		return
	}
	entry.TestedMinVersion = nonEmptyString(comp.TestedRange.Min)
	entry.TestedMaxVersion = nonEmptyString(comp.TestedRange.Max)
	entry.CompatStatus = declaredCompatStatus(comp.Status)
	entry.VersionMajor = comp.Major
	entry.UntestedMajor = comp.NewMajor
}

func applyInstalledMajors(entry *DeclarationInstallation, inst *contract.Installation) {
	if inst == nil || len(inst.Majors) < 2 {
		return
	}
	out := make([]DeclarationInstalledMajor, 0, len(inst.Majors))
	for _, m := range inst.Majors {
		major := m.Major
		if major == "" {
			major = m.Compatibility.Major
		}
		if major == "" || m.Version == "" {
			continue
		}
		out = append(out, DeclarationInstalledMajor{
			Major:            major,
			Version:          m.Version,
			TestedMinVersion: nonEmptyString(m.Compatibility.TestedRange.Min),
			TestedMaxVersion: nonEmptyString(m.Compatibility.TestedRange.Max),
			CompatStatus:     declaredCompatStatus(m.Compatibility.Status),
			UntestedMajor:    m.Compatibility.NewMajor,
			IsDefault:        entry.VersionMajor != "" && major == entry.VersionMajor,
		})
	}
	if len(out) >= 2 {
		entry.InstalledMajors = out
	}
}

func declaredCompatStatus(s toolcompat.Status) apiv3.CompatStatus {
	switch s {
	case toolcompat.StatusSupported:
		return apiv3.CompatStatusSupported
	case toolcompat.StatusBelowMin:
		return apiv3.CompatStatusUnsupportedOlder
	case toolcompat.StatusAboveMax:
		return apiv3.CompatStatusUntestedNewer
	default:
		return apiv3.CompatStatusUnknown
	}
}

func nonEmptyString(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}
