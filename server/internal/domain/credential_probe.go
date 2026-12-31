package domain

import (
	"time"

	"odea/shared/apiv3"
)

const (
	unverifiedCredentialProbeInterval = 10 * time.Minute
	exhaustedCredentialProbeInterval  = 30 * time.Minute
)

type MachineLastSeen struct {
	ID     int64
	Name   string
	SeenAt *time.Time
}

func CredentialProbeDue(state CredentialState, lastProbe *time.Time, now time.Time) bool {
	switch state {
	case CredentialStateUnverified:
		return lastProbe == nil || now.Sub(*lastProbe) >= unverifiedCredentialProbeInterval
	case CredentialStateExhausted:
		return lastProbe == nil || now.Sub(*lastProbe) >= exhaustedCredentialProbeInterval
	default:
		return false
	}
}

func CredentialProbeMachine(acc ToolAccount, machines []MachineLastSeen, choices map[int64][]InventoryChoice, now time.Time) (MachineLastSeen, bool) {
	var chosen MachineLastSeen
	found := false
	for _, machine := range machines {
		online := IsMachineOnline(MachineLiveness{ConnectorSeenAt: machine.SeenAt}, now, MachineConnectorWindow, MachineSessionWindow)
		if !online || !leasableOnMachine(acc, machine.Name, choices[machine.ID]) {
			continue
		}
		if !found || machine.SeenAt.After(*chosen.SeenAt) {
			chosen, found = machine, true
		}
	}
	return chosen, found
}

func ManagedAccountsForMachine(accounts []ToolAccount, machineName string, choices []InventoryChoice) []ToolAccount {
	var out []ToolAccount
	for _, acc := range accounts {
		if leasableOnMachine(acc, machineName, choices) {
			out = append(out, acc)
		}
	}
	return out
}

func leasableOnMachine(acc ToolAccount, machineName string, choices []InventoryChoice) bool {
	if acc.CredentialCustody != CredentialCustodyOdeaManaged || acc.AccessMode != AccessModeAPIKey ||
		acc.CredentialState == CredentialStateAbsent || acc.Suspended || acc.EndedAt != nil {
		return false
	}
	return MachineAllowedForAccount(acc, ReadCapabilities(acc.Capabilities).Machines[machineName], choices)
}

func CredentialStateAfterProbe(status apiv3.CredentialProbeStatus) (CredentialState, bool) {
	switch status {
	case apiv3.CredentialProbeValid:
		return CredentialStateValid, true
	case apiv3.CredentialProbeRefused:
		return CredentialStateRevokedByProvider, true
	case apiv3.CredentialProbeExhausted:
		return CredentialStateExhausted, true
	default:
		return "", false
	}
}

func CredentialStateAfterTurnFailure(kind apiv3.TurnFailureKind) (CredentialState, bool) {
	switch kind {
	case apiv3.TurnFailureCredential:
		return CredentialStateRevokedByProvider, true
	case apiv3.TurnFailureQuota:
		return CredentialStateExhausted, true
	default:
		return "", false
	}
}
