package machines

import (
	"context"
	"log/slog"

	"odea/server/internal/domain"
	machinesports "odea/server/internal/ports/machines"
	"odea/shared/apiv3"
)

// Stores groups the machine repositories used by Service.
type Stores struct {
	Machines          machinesports.Machines
	Overview          machinesports.Overview
	OverviewInventory machinesports.OverviewInventory
	OverviewAccounts  machinesports.OverviewAccounts
	RepoApprovals     machinesports.RepoApprovals
	RepoInventory     machinesports.RepoInventory
	RepoProposals     machinesports.RepoProposals
	AdminDetails      machinesports.AdminDetails
	// Logger receives the WARN of a part that cannot be read; nil means slog.Default().
	Logger *slog.Logger
}

// Service provides machine directory queries for agents and operators.
type Service struct {
	stores Stores
}

// NewService wires a machine Service with its repositories.
func NewService(stores Stores) *Service {
	return &Service{stores: stores}
}

// ListMachines returns active machines visible to the authenticated actor.
func (s *Service) ListMachines(ctx context.Context, actor domain.Actor, includeRetired bool) ([]domain.Machine, error) {
	if !actor.IsAuthenticated() {
		return nil, domain.Unauthorized(
			apiv3.CodeMissingToken,
			"Authentication is required to list machines.",
			"Provide a valid machine token or interface session.",
		)
	}
	ownerFilter := actor.UserID
	if actor.CanAdmin() {
		ownerFilter = 0
	}
	return s.stores.Machines.ListMachines(ctx, ownerFilter, includeRetired)
}

// ListAdminMachines returns the full machine inventory for platform operators.
func (s *Service) ListAdminMachines(ctx context.Context, actor domain.Actor, includeRetired bool) ([]domain.Machine, error) {
	if !actor.CanAdmin() {
		return nil, domain.Forbidden(
			apiv3.CodeNotOperator,
			"Operator privileges are required to access admin machine management.",
			"Authenticate as a platform operator and retry.",
		)
	}
	return s.stores.Machines.ListMachines(ctx, 0, includeRetired)
}

// ValidateSelfRevoke verifies that the caller is an enrolled,
// non-interface machine of kind "machine" allowed to revoke its own token.
func ValidateSelfRevoke(actor domain.Actor, kind string, isInterface bool) error {
	if actor.Kind != domain.ActorMachine || actor.MachineID <= 0 {
		return domain.Forbidden(
			apiv3.CodeAccessDenied,
			"Only a machine token can revoke itself.",
			"Authenticate with a machine X-Odea-Token or revoke from the web interface.",
		)
	}
	if actor.MachineIsInterface || isInterface {
		return domain.Forbidden(
			apiv3.CodeAccessDenied,
			"An interface machine cannot revoke itself.",
			"Manage interface sessions from the web interface.",
		)
	}
	if kind != "machine" {
		return domain.Forbidden(
			apiv3.CodeAccessDenied,
			"Only a machine token can revoke itself; application tokens must be revoked by an operator.",
			"Revoke the application token from the Machines view.",
		)
	}
	return nil
}
