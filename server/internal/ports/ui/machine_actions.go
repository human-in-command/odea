package ui

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

// MachineActionsRepository persists operator lifecycle mutations on machines
// triggered from /api/v3/admin/machines/* and /api/v3/ui/machines/*.
type MachineActionsRepository interface {
	GetOwnedMachine(ctx context.Context, machineID, ownerUserID int64) (domain.Machine, error)
	RevokeMachine(ctx context.Context, machineID int64, now time.Time, revokedBy, reason string) (sessionsEnded int64, err error)
	WithdrawMachine(ctx context.Context, machineID, actorUserID int64, now time.Time, revokedBy, reason string) (sessionsEnded int64, err error)
	MergeMachine(ctx context.Context, srcMachineID, dstMachineID, actorUserID int64, now time.Time, revokedBy, reason string) (sessionsEnded int64, err error)
}

// GlobalMCPDecider validates a global_mcp request against the machine context
// and returns the normalized key and whether the decision is a removal.
type GlobalMCPDecider func(existingChoices map[string]string, detectedNames []string, localAllowed *[]string) (key string, remove bool, err error)

// MachineInventoryRepository persists operator inventory choices and ignored
// repositories on owned machines.
type MachineInventoryRepository interface {
	GetOwnedToolAccountKey(ctx context.Context, accountID, ownerUserID int64) (string, error)
	// DecideGlobalMCP reads the machine's global MCP context and applies the
	// decision returned by decide in one transaction that locks the machine
	// row, so concurrent first decisions cannot both skip the confirmation.
	// decide returns the key to write and whether to delete it instead.
	DecideGlobalMCP(ctx context.Context, machineID int64, state string, decidedAt time.Time, decidedBy string, decide GlobalMCPDecider) error
	UpsertInventoryChoice(ctx context.Context, machineID int64, kind, key, state string, decidedAt time.Time, decidedBy string) error
	SetIgnoredRepository(ctx context.Context, machineID int64, key string, ignored bool, ignoredAt time.Time, ignoredBy string) error
}
