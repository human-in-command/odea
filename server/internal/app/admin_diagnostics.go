package app

import (
	"context"
	"time"

	"odea/server/internal/ports"
)

// ListAuthRefusals returns a page of authentication refusals and their total. The caller checks the administrator privilege.
func (s *AuthService) ListAuthRefusals(ctx context.Context, limit, offset int) ([]ports.AuthRefusalRow, int64, error) {
	return s.auth.ListAuthRefusals(ctx, limit, offset)
}

// ListWriteRefusals returns a page of refused writes and the total matching the filter. The caller checks the administrator privilege.
func (s *AuthService) ListWriteRefusals(ctx context.Context, f ports.WriteRefusalFilter, limit, offset int) ([]ports.WriteRefusalRow, int64, error) {
	return s.auth.ListWriteRefusals(ctx, f, limit, offset)
}

// ProbeWrite proves the database accepts writes (the health write self-test).
func (s *AuthService) ProbeWrite(ctx context.Context, now time.Time) error {
	return s.auth.ProbeWrite(ctx, now)
}

// AdminMachineDetails is what the admin machine inventory adds to its machines.
type AdminMachineDetails struct {
	Tokens     []ports.AdminMachineTokenRow
	MergedInto map[int64]string
	Identities []ports.AdminMachineIdentityRow
}

// GetAdminMachineDetails reads, best effort, the active tokens, merge targets and agent
// identities of machines; a part that cannot be read stays empty.
func (s *MachineService) GetAdminMachineDetails(ctx context.Context, machineIDs []int64, pulseCutoff time.Time) AdminMachineDetails {
	var d AdminMachineDetails
	if tokens, err := s.machines.ListActiveMachineTokens(ctx, machineIDs); err == nil {
		d.Tokens = tokens
	}
	if merged, err := s.machines.ListMergedIntoNames(ctx, machineIDs); err == nil {
		d.MergedInto = merged
	}
	if identities, err := s.machines.ListMachineAgentIdentities(ctx, machineIDs, pulseCutoff); err == nil {
		d.Identities = identities
	}
	return d
}

// ListConnectorSessionMeta returns, best effort, the deliverer and last measure of sessions.
func (s *SessionService) ListConnectorSessionMeta(ctx context.Context, sessionIDs []int64) []ports.ConnectorSessionMeta {
	meta, err := s.sessions.ListConnectorSessionMeta(ctx, sessionIDs)
	if err != nil {
		return nil
	}
	return meta
}

// ListInstallationsDeclaredModels returns, best effort, the models the installations of machines declare.
func (s *SessionService) ListInstallationsDeclaredModels(ctx context.Context, machineIDs []int64) []ports.MachineDeclaredModelsRow {
	rows, err := s.sessions.ListInstallationsDeclaredModels(ctx, machineIDs)
	if err != nil {
		return nil
	}
	return rows
}
