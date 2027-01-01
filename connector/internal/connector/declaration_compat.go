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
