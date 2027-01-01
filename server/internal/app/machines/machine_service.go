package machines

import (
	"context"
	"log/slog"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
	machinesports "odea/server/internal/ports/machines"
	"odea/shared/apiv3"
)

type Stores struct {
	Machines          machinesports.Machines
	Overview          machinesports.Overview
	OverviewInventory machinesports.OverviewInventory
	OverviewAccounts  machinesports.OverviewAccounts
	RepoApprovals     machinesports.RepoApprovals
	RepoInventory     machinesports.RepoInventory
	RepoProposals     machinesports.RepoProposals
	AdminDetails      machinesports.AdminDetails
	ToolUpdates       machinesports.ToolUpdates
	ProjectCommands   machinesports.ProjectCommands
	Tx                ports.TxManager
	// Logger receives the WARN of a part that cannot be read; nil means slog.Default().
	Logger *slog.Logger
}

type Service struct {
	stores    Stores
	spawnable func(ctx context.Context, ownerUserID int64) (map[int64][]domain.Installation, error)
}

func (s *Service) SetSpawnableInstallations(fn func(ctx context.Context, ownerUserID int64) (map[int64][]domain.Installation, error)) {
	s.spawnable = fn
}

func NewService(stores Stores) *Service {
	return &Service{stores: stores}
}

func (s *Service) ListMachines(ctx context.Context, actor domain.Actor, includeRetired bool) ([]domain.Machine, error) {
	if !actor.IsAuthenticated() {
		return nil, domain.Unauthorized(
			apiv3.CodeMissingToken,
			"Authentication is required to list machines.",
			"Provide a valid machine token or interface session.",
		)
	}
	if actor.UserID <= 0 {
		return []domain.Machine{}, nil
	}
	return s.stores.Machines.ListMachines(ctx, actor.UserID, includeRetired)
}

func (s *Service) ListAdminMachines(ctx context.Context, actor domain.Actor, includeRetired bool) ([]domain.Machine, error) {
	if !domain.CanReadAdminResource(actor, domain.AdminReadMachines) {
		return nil, domain.Forbidden(
			apiv3.CodeNotOperator,
			"Operator privileges are required to access admin machine management.",
			"Authenticate as a platform operator and retry.",
		)
	}
	return s.stores.Machines.ListMachines(ctx, 0, includeRetired)
}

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
