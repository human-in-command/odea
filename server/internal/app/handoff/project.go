package handoff

import (
	"context"
	"fmt"

	"odea/server/internal/domain"
)

type handoffProject struct {
	marks    domain.ProjectMarks
	accounts []domain.ToolAccount
	machine  []domain.Installation
	closed   []domain.TriedAttempt
}

func (s *Service) loadHandoffProject(ctx context.Context, sess domain.SessionDetail) (handoffProject, error) {
	marks, err := s.accounts.ProjectMarksOfSession(ctx, sess)
	if err != nil || (!marks.ClientZDR && !marks.NoSupervised) {
		return handoffProject{marks: marks}, domain.ReadFailed(err)
	}
	p := handoffProject{marks: marks}
	if p.accounts, err = s.stores.ToolAccounts.ListToolAccountsByOwner(ctx, sess.OwnerUserID); err != nil {
		return handoffProject{}, domain.ReadFailed(fmt.Errorf("list tool accounts for owner %d: %w", sess.OwnerUserID, err))
	}
	if p.machine, err = s.stores.Installations.ListInstallationsByMachine(ctx, sess.MachineID); err != nil {
		return handoffProject{}, domain.ReadFailed(fmt.Errorf("list installations for machine %d: %w", sess.MachineID, err))
	}
	return p, nil
}

func (p handoffProject) check(tool, model string) error {
	if ref := domain.CheckProjectTool(p.marks, tool, p.machine, p.accounts); ref != nil {
		return ref
	}
	if ref := domain.CheckProjectModel(p.marks, tool, model, p.machine, p.accounts); ref != nil {
		return ref
	}
	return nil
}
