package structures

import (
	"context"

	"odea/server/internal/domain"
)

func (s *Service) InstallForAgent(ctx context.Context, actor domain.Actor, setup CrewSetup) (domain.StructureSheet, error) {
	editor, caller, err := s.agentCaller(ctx, actor)
	if err != nil {
		return domain.StructureSheet{}, err
	}
	setup.Mode = domain.CrewObserves
	installed, err := s.Install(ctx, actor, setup)
	if !isWritten(err) {
		return domain.StructureSheet{}, err
	}
	view, err := s.viewWritten(ctx, editor, domain.StructureVersion{StructureID: setup.StructureID, Number: setup.Version})
	view.Request, view.Installed, view.Fill = installed.Request, installed.Installed, installed.Fill
	return s.writtenSheet(ctx, actor, editor, caller, view, setup.Version, err)
}

func (s *Service) SwitchModeForAgent(ctx context.Context, actor domain.Actor, crewID int64, mode domain.CrewMode, reason string) (domain.StructureSheet, error) {
	return s.changeForAgent(ctx, actor, func(domain.StructureEditor) (StructureView, error) {
		return s.SwitchMode(ctx, actor, crewID, mode, reason)
	})
}

func (s *Service) ReplaceForAgent(ctx context.Context, actor domain.Actor, crewID, structureID int64, reason string) (domain.StructureSheet, error) {
	return s.changeForAgent(ctx, actor, func(editor domain.StructureEditor) (StructureView, error) {
		record, err := s.structures.GetStructure(ctx, editor.OwnerUserID, structureID)
		if err != nil {
			return StructureView{}, err
		}
		return s.Replace(ctx, actor, crewID, structureID, record.FollowedVersion(), Decision{Reason: reason})
	})
}

func (s *Service) RemoveForAgent(ctx context.Context, actor domain.Actor, crewID int64, reason string) (domain.StructureSheet, error) {
	return s.changeForAgent(ctx, actor, func(domain.StructureEditor) (StructureView, error) {
		return s.Remove(ctx, actor, crewID, Decision{Reason: reason})
	})
}

func (s *Service) changeForAgent(ctx context.Context, actor domain.Actor, change func(domain.StructureEditor) (StructureView, error)) (domain.StructureSheet, error) {
	editor, caller, err := s.agentCaller(ctx, actor)
	if err != nil {
		return domain.StructureSheet{}, err
	}
	view, err := change(editor)
	return s.writtenSheet(ctx, actor, editor, caller, view, view.Version.Number, err)
}
