package connector

import (
	"odea/connector/internal/contract"
	"odea/shared/apiv3"
	"odea/shared/toolcompat"
)

// Tested-range declaration of an installation: the bounds of the tool's tested
// range and the status of the installed version against it, as the server
// stores them in installations.

// applyTestedRange sets the compatibility fields of an installation
// declaration from its compatibility payload. A nil payload, or one without
// bounds, leaves them all absent.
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

// declaredCompatStatus translates the connector's status to the closed list
// the server stores in installations.compat_status.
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

// nonEmptyString returns a pointer to s, or nil when s is empty.
func nonEmptyString(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}
