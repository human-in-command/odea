package ports

import "context"

// SessionPathCandidateRow is a session a path reference (`#code` or active role) may
// designate.
type SessionPathCandidateRow struct {
	ID     int64
	Handle string
	Code   string
	Role   string
	ByCode bool
	IsLive bool
}

// OrchestrationRoutingRepository resolves what the orchestration routes name: a
// machine by name, a session by code or role, a thread subject, and records a machine's
// declaration.
type OrchestrationRoutingRepository interface {
	// FindActiveOwnedMachineIDByName returns the id of the owner's active, unmerged machine
	// of that name (case-insensitive), or domain.ErrNotFound.
	FindActiveOwnedMachineIDByName(ctx context.Context, ownerUserID int64, name string) (int64, error)
	// ListSessionPathCandidates lists the sessions whose code, or whose role while live and
	// no handle is given, matches code; every machine when canAdmin, else the owner's.
	ListSessionPathCandidates(ctx context.Context, canAdmin bool, ownerUserID int64, code, handle string) ([]SessionPathCandidateRow, error)
	// UpdateMachineDeclaration replaces a machine's declared capabilities; system is kept
	// when nil.
	UpdateMachineDeclaration(ctx context.Context, machineID int64, capabilities, system []byte) error
	GetThreadSubject(ctx context.Context, threadID int64) (string, error)
}
