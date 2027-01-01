package apiv3

import "strings"

// CapabilityAbsenceKind classifies why a declared capability is absent.
type CapabilityAbsenceKind string

const (
	CapabilityUnsupported CapabilityAbsenceKind = "unsupported"
	// Does not apply to the adapter's execution mode: e.g. interactive permissions on a headless CLI, or host session listing when only spawned sessions exist.
	CapabilityNotApplicable CapabilityAbsenceKind = "not_applicable"
	// The adapter implements the capability, but a local, transient or inventory precondition is currently unmet.
	CapabilityUnavailable CapabilityAbsenceKind = "unavailable"
)

func NormalizeCapabilityAbsenceKind(raw string) CapabilityAbsenceKind {
	switch CapabilityAbsenceKind(strings.ToLower(strings.TrimSpace(raw))) {
	case CapabilityUnsupported:
		return CapabilityUnsupported
	case CapabilityNotApplicable:
		return CapabilityNotApplicable
	case CapabilityUnavailable:
		return CapabilityUnavailable
	default:
		return ""
	}
}
