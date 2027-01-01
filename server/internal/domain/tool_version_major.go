package domain

import (
	"fmt"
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
