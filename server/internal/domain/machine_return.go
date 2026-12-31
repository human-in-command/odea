package domain

import (
	"fmt"
	"time"

	"odea/shared/apiv3"
)

type MachineReturn struct {
	Name       string
	RetiredAt  *time.Time
	MergedInto string
}

func (m MachineReturn) Check(grantedAt time.Time) *Refusal {
	if m.RetiredAt == nil {
		return nil
	}
	if m.MergedInto != "" {
		return Conflict(
			apiv3.CodeMachineRetired,
			fmt.Sprintf("Machine %q was merged into %q and does not come back.", m.Name, m.MergedInto),
			fmt.Sprintf("Reconnect %q, or choose another name.", m.MergedInto),
		)
	}
	if !grantedAt.After(*m.RetiredAt) {
		return MachineRetiredRefusal(m.Name)
	}
	return nil
}

func MachineRetiredRefusal(name string) *Refusal {
	return Conflict(
		apiv3.CodeMachineRetired,
		fmt.Sprintf("Machine %q is retired.", name),
		`In Odea, Machines screen, "Retired": take the line of "Reconnect" next to it, or choose another name.`,
	)
}
