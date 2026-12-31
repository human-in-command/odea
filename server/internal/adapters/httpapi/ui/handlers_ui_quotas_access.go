package ui

import (
	"time"

	"odea/server/internal/domain"
)

type quotaMeasurementCapabilities struct {
	BalanceRead      domain.CapabilityAnswerState `json:"balance_read"`
	SlotsRead        domain.CapabilityAnswerState `json:"slots_read"`
	CredentialInject domain.CapabilityAnswerState `json:"credential_inject"`
}

type quotaMachineAccess struct {
	MachineID     int64                    `json:"machine_id"`
	MachineName   string                   `json:"machine_name"`
	State         domain.AccessState       `json:"state"`
	ReasonCode    *domain.AccessReasonCode `json:"reason_code"`
	LocalConflict bool                     `json:"local_conflict"`
	CheckedAt     *string                  `json:"checked_at"`
	ReconnectTool *string                  `json:"reconnect_tool"`
}

func enrichQuotaAccess(entry *quotaAccountItem, acc quotaAccount, machines []domain.MachineSnapshot) {
	measured := domain.AccountMeasurementCapabilities(acc.subscription.ID, acc.caps, machines)
	entry.MeasurementCapabilities = quotaMeasurementCapabilities(measured)
	accesses := domain.AccountMachineAccesses(acc.subscription, acc.caps.Machines, machines)
	entry.EntrustStopsTools = domain.KeyEntrustStops(acc.subscription, acc.caps.Machines, machines)
	if entry.EntrustStopsTools == nil {
		entry.EntrustStopsTools = []string{}
	}
	entry.EntrustFromMachines = append([]string{}, domain.KeyEntrustMachines(acc.subscription, acc.caps.Machines, machines)...)
	entry.MachineAccess = make([]quotaMachineAccess, 0, len(accesses))
	for _, a := range accesses {
		item := quotaMachineAccess{
			MachineID:     a.Access.MachineID,
			MachineName:   a.MachineName,
			State:         a.Access.State,
			LocalConflict: a.Access.LocalConflict,
		}
		if a.Access.ReasonCode != "" {
			item.ReasonCode = new(a.Access.ReasonCode)
		}
		if !a.Access.CheckedAt.IsZero() {
			item.CheckedAt = new(a.Access.CheckedAt.UTC().Format(time.RFC3339Nano))
		}
		if a.ReconnectTool != "" {
			item.ReconnectTool = new(a.ReconnectTool)
		}
		entry.MachineAccess = append(entry.MachineAccess, item)
	}
}
