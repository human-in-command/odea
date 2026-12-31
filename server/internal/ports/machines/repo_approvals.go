package machines

import (
	"context"
	"time"
)

type MachineOwnerTarget struct {
	MachineID   int64
	MachineName string
	OwnerUserID int64
}

type MachineInstallationCapsRow struct {
	ID           int64
	MachineID    int64
	Tool         string
	Capabilities []byte
	MeasuredAt   *time.Time
}

type OwnedMachineNameRow struct {
	ID   int64
	Name string
}

type RepoApprovalInventoryChoiceRow struct {
	MachineID     int64
	Kind          string
	Key           string
	State         string
	DecidedAt     time.Time
	RequestedAt   *time.Time
	RequestedName *string
}

type ProposalMachineTarget struct {
	MachineID   int64
	MachineName string
	OwnerUserID int64
	Kind        string
	IsOperator  bool
	IsInterface bool
	RetiredAt   *time.Time
}

type ProposedRepoUpsertResult struct {
	Updated       bool
	State         string
	RequestedAt   *time.Time
	RequestedName *string
}

type RepoApprovals interface {
	GetMachineOwnerUserID(ctx context.Context, machineID int64) (int64, error)
	FindActiveMachineForApproval(ctx context.Context, ownerUserID int64, machineName string, fallbackMachineID int64) (MachineOwnerTarget, error)
	GetRepositoryInventoryChoiceState(ctx context.Context, machineID int64, canonicalKey string) (string, error)
	ListIgnoredRepoKeysForMachine(ctx context.Context, machineID int64) ([]string, error)
}

type RepoInventory interface {
	LoadRepoInventory(ctx context.Context, ownerUserID int64) (RepoInventorySnapshot, error)
	ListInventoryChoicesForMachines(ctx context.Context, machineIDs []int64) ([]RepoApprovalInventoryChoiceRow, error)
}

type RepoProposals interface {
	IsLiaisonSession(ctx context.Context, sessionID int64) (bool, error)
	FindMachineByOwnerAndNameForProposal(ctx context.Context, ownerUserID int64, machineName string) (ProposalMachineTarget, error)
	UpsertProposedRepositoryChoice(ctx context.Context, machineID int64, canonicalKey string, requestedName *string, now time.Time, decidedBy string) (ProposedRepoUpsertResult, error)
}
