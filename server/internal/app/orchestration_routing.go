package app

import (
	"context"

	"odea/server/internal/ports"
)

// FindActiveOwnedMachineIDByName returns the owner's active machine of that name, false
// when there is none (or on a read error: the caller then keeps its own value).
func (s *OrchestrationService) FindActiveOwnedMachineIDByName(ctx context.Context, ownerUserID int64, name string) (int64, bool) {
	id, err := s.repo.FindActiveOwnedMachineIDByName(ctx, ownerUserID, name)
	return id, err == nil
}

// ListSessionPathCandidates lists the sessions a code or an active role may designate.
func (s *OrchestrationService) ListSessionPathCandidates(ctx context.Context, canAdmin bool, ownerUserID int64, code, handle string) ([]ports.SessionPathCandidateRow, error) {
	return s.repo.ListSessionPathCandidates(ctx, canAdmin, ownerUserID, code, handle)
}

// UpdateMachineDeclaration records the capabilities (and the system, when given) a machine declares.
func (s *OrchestrationService) UpdateMachineDeclaration(ctx context.Context, machineID int64, capabilities, system []byte) error {
	return s.repo.UpdateMachineDeclaration(ctx, machineID, capabilities, system)
}

// ThreadSubject returns the subject of a thread, empty when it cannot be read.
func (s *OrchestrationService) ThreadSubject(ctx context.Context, threadID int64) string {
	subject, err := s.repo.GetThreadSubject(ctx, threadID)
	if err != nil {
		return ""
	}
	return subject
}
