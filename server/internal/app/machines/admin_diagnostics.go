package machines

import (
	"context"
	"time"

	machinesports "odea/server/internal/ports/machines"
)

// AdminMachineDetails is what the admin machine inventory adds to its machines.
type AdminMachineDetails struct {
	Tokens     []machinesports.AdminMachineTokenRow
	MergedInto map[int64]string
	Identities []machinesports.AdminMachineIdentityRow
}

// GetAdminMachineDetails reads, best effort, the active tokens, merge targets and agent
// identities of machines; a part that cannot be read stays empty.
func (s *Service) GetAdminMachineDetails(ctx context.Context, machineIDs []int64, pulseCutoff time.Time) AdminMachineDetails {
	var d AdminMachineDetails
	if tokens, err := s.stores.AdminDetails.ListActiveMachineTokens(ctx, machineIDs); err == nil {
		d.Tokens = tokens
	}
	if merged, err := s.stores.AdminDetails.ListMergedIntoNames(ctx, machineIDs); err == nil {
		d.MergedInto = merged
	}
	if identities, err := s.stores.AdminDetails.ListMachineAgentIdentities(ctx, machineIDs, pulseCutoff); err == nil {
		d.Identities = identities
	}
	return d
}
