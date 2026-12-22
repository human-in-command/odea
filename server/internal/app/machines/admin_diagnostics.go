package machines

import (
	"context"
	"time"

	"odea/server/internal/app/shared"
	machinesports "odea/server/internal/ports/machines"
	"odea/shared/apiv3"
)

// AdminMachineDetails is what the admin machine inventory adds to its machines.
type AdminMachineDetails struct {
	Tokens     []machinesports.AdminMachineTokenRow
	MergedInto map[int64]string
	Identities []machinesports.AdminMachineIdentityRow
	Unread     []apiv3.UnreadPart
}

// GetAdminMachineDetails reads the active tokens, merge targets and agent identities
// of machines; a part that cannot be read stays empty and is named in Unread.
func (s *Service) GetAdminMachineDetails(ctx context.Context, machineIDs []int64, pulseCutoff time.Time) AdminMachineDetails {
	var d AdminMachineDetails
	unread := shared.NewUnreadParts(s.stores.Logger)
	tokens, err := s.stores.AdminDetails.ListActiveMachineTokens(ctx, machineIDs)
	if unread.Read(ctx, apiv3.UnreadPartMachineTokens, err) {
		d.Tokens = tokens
	}
	merged, err := s.stores.AdminDetails.ListMergedIntoNames(ctx, machineIDs)
	if unread.Read(ctx, apiv3.UnreadPartMergeTargets, err) {
		d.MergedInto = merged
	}
	identities, err := s.stores.AdminDetails.ListMachineAgentIdentities(ctx, machineIDs, pulseCutoff)
	if unread.Read(ctx, apiv3.UnreadPartAgentIdentities, err) {
		d.Identities = identities
	}
	d.Unread = unread.List()
	return d
}
