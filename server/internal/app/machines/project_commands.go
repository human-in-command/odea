package machines

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"odea/server/internal/app/shared"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func (s *Service) ReportProjectCommands(
	ctx context.Context,
	actor domain.Actor,
	report apiv3.ProjectCommandsReport,
	now time.Time,
) ([]apiv3.ProjectCommandsVerdict, error) {
	if actor.Kind != domain.ActorMachine || actor.MachineID <= 0 {
		return nil, domain.Forbidden(apiv3.CodeConnectorOnly, "Only enrolled machine connectors may report project commands.",
			"Authenticate with a machine X-Odea-Token.")
	}
	if len(report.Projects) > domain.MaxReportedProjectCommandSets {
		return nil, domain.InvalidInput(apiv3.CodeInvalidField, "Too many projects in one report.", "Send at most 500 projects.")
	}
	for index, entry := range report.Projects {
		checked, refusal := domain.CheckProjectCommandsEntry(entry)
		if refusal != nil {
			return nil, refusal
		}
		report.Projects[index] = checked
	}
	verdicts := []apiv3.ProjectCommandsVerdict{}
	err := s.stores.Tx.WithinTx(ctx, func(txCtx context.Context) error {
		ownerUserID, err := s.stores.ProjectCommands.LockMachineForProjectCommands(txCtx, actor.MachineID)
		if err != nil {
			return err
		}
		known, err := s.stores.ProjectCommands.ListProjectCommandSets(txCtx, actor.MachineID)
		if err != nil {
			return err
		}
		for _, entry := range report.Projects {
			seen := domain.ProjectCommandSet{MachineID: actor.MachineID, OwnerUserID: ownerUserID,
				Project: entry.Project, Folder: entry.Folder, Commands: entry.Commands, SeenAt: now.UTC()}
			var verdict *apiv3.ProjectCommandsVerdict
			if known, verdict, err = s.observeProjectCommands(txCtx, known, seen); err != nil {
				return err
			}
			if verdict != nil {
				verdicts = append(verdicts, *verdict)
			}
		}
		for _, setID := range domain.StaleProjectCommandSets(known, now.UTC()) {
			if err := s.stores.ProjectCommands.DeleteProjectCommandSet(txCtx, setID); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("report project commands: %w", err)
	}
	return verdicts, nil
}

func (s *Service) observeProjectCommands(
	ctx context.Context,
	known []domain.ProjectCommandSet,
	seen domain.ProjectCommandSet,
) ([]domain.ProjectCommandSet, *apiv3.ProjectCommandsVerdict, error) {
	held, write, drop := domain.ObserveProjectCommands(known, seen)
	if drop != 0 {
		if err := s.stores.ProjectCommands.DeleteProjectCommandSet(ctx, drop); err != nil {
			return nil, nil, err
		}
		known = slices.DeleteFunc(known, func(set domain.ProjectCommandSet) bool { return set.ID == drop })
	}
	if held == nil {
		return known, nil, nil
	}
	if write {
		setID, err := s.stores.ProjectCommands.SaveProjectCommandSet(ctx, *held)
		if err != nil {
			return nil, nil, err
		}
		held.ID = setID
		known = slices.DeleteFunc(known, func(set domain.ProjectCommandSet) bool { return set.ID == setID })
		known = append(known, *held)
	}
	return known, &apiv3.ProjectCommandsVerdict{Folder: seen.Folder, Fingerprint: held.Fingerprint, State: held.State()}, nil
}

func (s *Service) loadPendingProjectCommands(ctx context.Context, snap *MachinesOverviewSnapshot, userID int64,
	unread *shared.UnreadParts) {
	if s.stores.ProjectCommands == nil {
		return
	}
	counts, err := s.stores.ProjectCommands.CountUnapprovedProjectCommands(ctx, userID)
	if unread.Read(ctx, apiv3.UnreadPartProjectCommands, err) {
		snap.PendingProjectCommands = counts
	}
}

func (s *Service) ListProjectCommands(ctx context.Context, actor domain.Actor, machineID int64) ([]domain.ProjectCommandSet, error) {
	var sets []domain.ProjectCommandSet
	err := s.stores.Tx.WithinTx(ctx, func(txCtx context.Context) error {
		var err error
		sets, err = s.ownedProjectCommands(txCtx, actor, machineID)
		return err
	})
	return sets, err
}

func (s *Service) DecideProjectCommands(
	ctx context.Context,
	actor domain.Actor,
	machineID int64,
	decision domain.ProjectCommandDecision,
) error {
	decision.Folder = domain.CanonicalRepoPathKey(decision.Folder)
	decision.DecidedBy = domain.ActorAuthorLabel(actor)
	return s.stores.Tx.WithinTx(ctx, func(txCtx context.Context) error {
		known, err := s.ownedProjectCommands(txCtx, actor, machineID)
		if err != nil {
			return err
		}
		decided, refusal := domain.DecideProjectCommands(known, decision)
		if refusal != nil {
			return refusal
		}
		for _, set := range decided {
			if _, err := s.stores.ProjectCommands.SaveProjectCommandSet(txCtx, set); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *Service) ownedProjectCommands(ctx context.Context, actor domain.Actor, machineID int64) ([]domain.ProjectCommandSet, error) {
	notFound := domain.NotFound(apiv3.CodeNotFound, "Machine not found.", "Choose one of your own machines.")
	if actor.Kind != domain.ActorOperator || actor.UserID <= 0 {
		return nil, notFound
	}
	ownerUserID, err := s.stores.ProjectCommands.LockMachineForProjectCommands(ctx, machineID)
	if errors.Is(err, domain.ErrNotFound) || (err == nil && ownerUserID != actor.UserID) {
		return nil, notFound
	}
	if err != nil {
		return nil, err
	}
	sets, err := s.stores.ProjectCommands.ListProjectCommandSets(ctx, machineID)
	if err != nil {
		return nil, err
	}
	return slices.Clip(sets), nil
}
