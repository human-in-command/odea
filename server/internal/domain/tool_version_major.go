package domain

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"odea/shared/apiv3"
)

type MajorConfirmation struct {
	MachineID    int64
	Tool         string
	VersionMajor string
	ConfirmedBy  string
	ConfirmedAt  time.Time
}

func InstallationAwaitsMajorConfirmation(inst Installation) bool {
	return inst.UntestedMajor && inst.MajorConfirmedAt == nil
}

func MajorAwaitsConfirmation(m InstalledToolMajor) bool {
	return m.UntestedMajor && m.MajorConfirmedAt == nil
}

func InstallationForMajor(inst Installation, major InstalledToolMajor) Installation {
	out := inst
	out.Version = major.Version
	out.VersionMajor = major.Major
	out.CompatStatus = major.CompatStatus
	out.TestedMinVersion = major.TestedMinVersion
	out.TestedMaxVersion = major.TestedMaxVersion
	out.UntestedMajor = major.UntestedMajor
	out.MajorConfirmedBy = major.MajorConfirmedBy
	out.MajorConfirmedAt = major.MajorConfirmedAt
	return out
}

func CompareMajorVersions(left, right string) int {
	numLeft, errLeft := strconv.Atoi(strings.TrimSpace(left))
	numRight, errRight := strconv.Atoi(strings.TrimSpace(right))
	if errLeft == nil && errRight == nil && numLeft >= 0 && numRight >= 0 {
		if c := cmp.Compare(numLeft, numRight); c != 0 {
			return c
		}
	}
	return cmp.Compare(strings.TrimSpace(left), strings.TrimSpace(right))
}

func SortInstalledToolMajors(majors []InstalledToolMajor) []InstalledToolMajor {
	if len(majors) == 0 {
		return nil
	}
	out := slices.Clone(majors)
	slices.SortFunc(out, func(a, b InstalledToolMajor) int {
		return CompareMajorVersions(a.Major, b.Major)
	})
	return out
}

func FindInstalledToolMajor(majors []InstalledToolMajor, major string) (InstalledToolMajor, bool) {
	want := strings.TrimSpace(major)
	if want == "" {
		return InstalledToolMajor{}, false
	}
	for _, m := range majors {
		if strings.TrimSpace(m.Major) == want {
			return m, true
		}
	}
	return InstalledToolMajor{}, false
}

func ResolveActiveInstallationMajor(selectedMajor string, majors []InstalledToolMajor) (InstalledToolMajor, bool, bool) {
	sorted := SortInstalledToolMajors(majors)
	if len(sorted) == 0 {
		return InstalledToolMajor{}, false, false
	}
	if chosen, ok := FindInstalledToolMajor(sorted, selectedMajor); ok {
		return chosen, true, true
	}
	var def *InstalledToolMajor
	for i := range sorted {
		if sorted[i].IsDefault {
			def = &sorted[i]
			break
		}
	}
	if def != nil && !def.UntestedMajor {
		return *def, false, true
	}
	for _, m := range sorted {
		if !m.UntestedMajor {
			return m, false, true
		}
	}
	if def != nil {
		return *def, false, true
	}
	return sorted[0], false, true
}

func CheckSetActiveMajor(inst Installation, machineName, targetMajor string, confirmUntested bool) (InstalledToolMajor, bool, *Refusal) {
	want := strings.TrimSpace(targetMajor)
	if want == "" {
		return InstalledToolMajor{}, false, InvalidInput(
			apiv3.CodeInvalidField,
			"A target major version is required.",
			"Specify one of the major versions installed on this machine.",
			apiv3.FieldProblem{Name: "major", Problem: "required"},
		)
	}
	chosen, ok := FindInstalledToolMajor(inst.InstalledMajors, want)
	if !ok {
		return InstalledToolMajor{}, false, InvalidInput(
			apiv3.CodeInvalidField,
			fmt.Sprintf("Major version %q of %s is not installed on %s.", want, inst.Tool, machineName),
			"Choose one of the major versions currently detected on this machine.",
			apiv3.FieldProblem{Name: "major", Problem: "not installed on machine"},
		)
	}
	if MajorAwaitsConfirmation(chosen) {
		if !confirmUntested {
			return chosen, false, UntestedMajorRefusal(InstallationForMajor(inst, chosen), machineName)
		}
		return chosen, true, nil
	}
	return chosen, false, nil
}

func ResolveHibernationWakeMajor(
	sessMajor string,
	sameTool bool,
	hasHandoffNote bool,
	inst Installation,
	machineName string,
) (HibernationWakeMajorDecision, *Refusal) {
	want := strings.TrimSpace(sessMajor)
	if !sameTool || want == "" {
		if InstallationAwaitsMajorConfirmation(inst) {
			return HibernationWakeMajorDecision{}, HandoffUntestedMajorRefusal(inst, machineName)
		}
		return HibernationWakeMajorDecision{
			Mode:         HibernationWakeActiveMajor,
			TargetMajor:  strings.TrimSpace(inst.VersionMajor),
			Installation: inst,
		}, nil
	}
	if matched, ok := matchSessionMajor(inst, want); ok {
		if InstallationAwaitsMajorConfirmation(matched) {
			return HibernationWakeMajorDecision{}, HandoffUntestedMajorRefusal(matched, machineName)
		}
		return HibernationWakeMajorDecision{
			Mode:         HibernationWakeSameMajor,
			TargetMajor:  strings.TrimSpace(matched.VersionMajor),
			Installation: matched,
		}, nil
	}
	if hasHandoffNote {
		if InstallationAwaitsMajorConfirmation(inst) {
			return HibernationWakeMajorDecision{}, HandoffUntestedMajorRefusal(inst, machineName)
		}
		return HibernationWakeMajorDecision{
			Mode:         HibernationWakeFallbackFresh,
			TargetMajor:  strings.TrimSpace(inst.VersionMajor),
			Installation: inst,
		}, nil
	}
	return HibernationWakeMajorDecision{}, Conflict(
		apiv3.CodeToolNotDetected,
		fmt.Sprintf("%s major version %s is no longer installed on %s, and no handoff note is available to start a fresh conversation on major %s.",
			inst.Tool, want, machineName, strings.TrimSpace(inst.VersionMajor)),
		fmt.Sprintf("Reinstall %s major %s on %s, or start a new session on the active major.", inst.Tool, want, machineName),
	)
}

func matchSessionMajor(inst Installation, want string) (Installation, bool) {
	if len(inst.InstalledMajors) > 0 {
		m, ok := FindInstalledToolMajor(inst.InstalledMajors, want)
		if !ok {
			return Installation{}, false
		}
		return InstallationForMajor(inst, m), true
	}
	cur := strings.TrimSpace(inst.VersionMajor)
	if cur == "" || cur == want {
		return inst, true
	}
	return Installation{}, false
}

func InstallationsForHibernationWake(installations []Installation, currentTool, sessMajor string) []Installation {
	want := strings.TrimSpace(sessMajor)
	if want == "" || strings.TrimSpace(currentTool) == "" {
		return installations
	}
	out := make([]Installation, len(installations))
	for i, inst := range installations {
		if strings.EqualFold(NormalizeToolAlias(inst.Tool), NormalizeToolAlias(currentTool)) {
			if matched, ok := matchSessionMajor(inst, want); ok {
				out[i] = matched
				continue
			}
		}
		out[i] = inst
	}
	return out
}

func WithoutInstallationsAwaitingMajorConfirmation(installations []Installation) []Installation {
	out := make([]Installation, 0, len(installations))
	for _, inst := range installations {
		if !InstallationAwaitsMajorConfirmation(inst) {
			out = append(out, inst)
		}
	}
	return out
}

func MajorConfirmedPool(installations []Installation, confirming bool) ([]Installation, *Installation) {
	confirmed := WithoutInstallationsAwaitingMajorConfirmation(installations)
	if len(confirmed) > 0 || len(installations) == 0 {
		return confirmed, nil
	}
	if confirming {
		return installations, nil
	}
	return confirmed, &installations[0]
}

func UntestedMajorRefusal(inst Installation, machine string) *Refusal {
	why := fmt.Sprintf("%s %s on %s is a new major version that Odea has not been tested with (tested: %s to %s).",
		inst.Tool, inst.Version, machine, inst.TestedMinVersion, inst.TestedMaxVersion)
	return Conflict(apiv3.CodeUntestedMajorVersion, why,
		"Confirm once for this major version on this machine with --confirm-untested-version, or choose another tool or machine.",
	).WithLaunchDetails(apiv3.LaunchRefusalDetails{
		ReasonCode:  new(string(apiv3.CodeUntestedMajorVersion)),
		Tool:        new(inst.Tool),
		Machine:     new(machine),
		ToolVersion: new(inst.Version),
		TestedMin:   new(inst.TestedMinVersion),
		TestedMax:   new(inst.TestedMaxVersion),
	})
}

func HandoffUntestedMajorRefusal(inst Installation, machine string) *Refusal {
	ref := UntestedMajorRefusal(inst, machine)
	ref.WhatToDo = "Launch a session with it once using --confirm-untested-version, or choose another tool or machine."
	return ref
}
