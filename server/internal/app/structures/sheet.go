package structures

import (
	"context"
	"errors"

	"odea/server/internal/domain"
)

func (s *Service) ListForAgent(ctx context.Context, actor domain.Actor) ([]domain.StructureRecord, error) {
	if _, _, err := s.agentCaller(ctx, actor); err != nil {
		return nil, err
	}
	return s.List(ctx, actor)
}

func (s *Service) Sheet(ctx context.Context, actor domain.Actor, structureID int64, number int) (domain.StructureSheet, error) {
	editor, caller, err := s.agentCaller(ctx, actor)
	if err != nil {
		return domain.StructureSheet{}, err
	}
	view, err := s.view(ctx, editor, structureID, number)
	if err != nil {
		return domain.StructureSheet{}, err
	}
	return s.sheetOf(ctx, actor, editor, caller, view, view.Record.FollowedVersion())
}

func (s *Service) CreateFromText(ctx context.Context, actor domain.Actor, text domain.Structure, reason string) (domain.StructureSheet, error) {
	editor, caller, err := s.agentCaller(ctx, actor)
	if err != nil {
		return domain.StructureSheet{}, err
	}
	var layout domain.StructureLayout
	if text.Layout != nil {
		layout = *text.Layout
	}
	view, err := s.Create(ctx, actor, Draft{Name: text.Name, Purpose: text.Purpose, Plan: text.Plan, Reason: reason}, layout)
	if err != nil {
		return domain.StructureSheet{}, err
	}
	return s.sheetOf(ctx, actor, editor, caller, view, view.Version.Number)
}

func (s *Service) SaveText(ctx context.Context, actor domain.Actor, structureID int64, baseVersion int, text domain.Structure, reason string) (domain.StructureSheet, error) {
	editor, caller, err := s.agentCaller(ctx, actor)
	if err != nil {
		return domain.StructureSheet{}, err
	}
	base, err := s.versions.GetStructureVersion(ctx, editor.OwnerUserID, structureID, baseVersion)
	if err != nil && !errors.Is(err, domain.ErrNotFound) {
		return domain.StructureSheet{}, err
	}
	kept := text.Plan.KeptDocuments(base.Documents)
	readable, err := s.agentDocumentTitles(ctx, actor, editor.OwnerUserID, kept)
	if err != nil {
		return domain.StructureSheet{}, err
	}
	draft := Draft{Name: text.Name, Purpose: text.Purpose, Plan: text.Plan, Documents: kept, Reason: reason}
	if refusal := domain.CheckAgentDocuments(base.Snapshot(), draft.snapshot(), readable); refusal != nil {
		return domain.StructureSheet{}, refusal
	}
	view, err := s.Save(ctx, actor, structureID, baseVersion, draft, false)
	if err != nil {
		return domain.StructureSheet{}, err
	}
	compared := view.Record.LastValidated
	if view.Request != nil {
		compared = view.Request.BaseVersion
	}
	if compared == 0 {
		compared = baseVersion
	}
	return s.sheetOf(ctx, actor, editor, caller, view, compared)
}

func (s *Service) InstallForAgent(ctx context.Context, actor domain.Actor, setup CrewSetup) (domain.StructureSheet, error) {
	editor, caller, err := s.agentCaller(ctx, actor)
	if err != nil {
		return domain.StructureSheet{}, err
	}
	setup.Mode = domain.CrewObserves
	installed, err := s.Install(ctx, actor, setup)
	if err != nil {
		return domain.StructureSheet{}, err
	}
	view, err := s.view(ctx, editor, setup.StructureID, setup.Version)
	if err != nil {
		return domain.StructureSheet{}, err
	}
	view.Request = installed.Request
	return s.sheetOf(ctx, actor, editor, caller, view, setup.Version)
}

func (s *Service) ValidateForAgent(ctx context.Context, actor domain.Actor, structureID int64, number int, reason string) (domain.StructureSheet, error) {
	editor, caller, err := s.agentCaller(ctx, actor)
	if err != nil {
		return domain.StructureSheet{}, err
	}
	record, err := s.structures.GetStructure(ctx, editor.OwnerUserID, structureID)
	if err != nil {
		return domain.StructureSheet{}, err
	}
	view, err := s.Validate(ctx, actor, structureID, number, record.LastValidated, Decision{Reason: reason})
	if err != nil {
		return domain.StructureSheet{}, err
	}
	return s.sheetOf(ctx, actor, editor, caller, view, view.Record.FollowedVersion())
}

func (s *Service) agentCaller(ctx context.Context, actor domain.Actor) (domain.StructureEditor, domain.StructureCaller, error) {
	editor, refusal := domain.StructureEditorOf(actor)
	if refusal != nil {
		return editor, domain.StructureCaller{}, refusal
	}
	caller, err := s.callerOf(ctx, editor)
	if err != nil {
		return editor, caller, err
	}
	if refusal := caller.CheckReader(); refusal != nil {
		return editor, caller, refusal
	}
	return editor, caller, nil
}

func (s *Service) sheetOf(ctx context.Context, actor domain.Actor, editor domain.StructureEditor, caller domain.StructureCaller, view StructureView, comparedWith int) (domain.StructureSheet, error) {
	sheet := domain.StructureSheet{
		Record: view.Record, Version: view.Version, Missing: view.Missing, HiddenCrews: view.HiddenCrews,
		Request: view.Request, VersionRequest: view.VersionRequest,
	}
	var err error
	if sheet.DocumentTitles, err = s.agentDocumentTitles(ctx, actor, editor.OwnerUserID, view.Version.Documents); err != nil {
		return sheet, err
	}
	plans := map[int]domain.StructurePlan{view.Version.Number: view.Version.Plan}
	for _, crew := range view.Crews {
		if _, known := plans[crew.Version]; !known {
			followed, err := s.versions.GetStructureVersion(ctx, editor.OwnerUserID, crew.StructureID, crew.Version)
			if err != nil {
				return sheet, err
			}
			plans[crew.Version] = followed.Plan
		}
		shown, err := s.sheetCrew(ctx, caller, crew, plans[crew.Version])
		if err != nil {
			return sheet, err
		}
		sheet.Crews = append(sheet.Crews, shown)
	}
	if comparedWith != view.Version.Number {
		former, err := s.versions.GetStructureVersion(ctx, editor.OwnerUserID, view.Record.ID, comparedWith)
		if err != nil {
			return sheet, err
		}
		comparison := domain.CompareStructures(former.Snapshot(), view.Version.Snapshot())
		sheet.ComparedWith, sheet.Comparison = comparedWith, &comparison
	}
	if view.Missing == nil && view.Version.Number == view.Record.FollowedVersion() {
		sheet.Install = caller.AskChange(domain.StructureChangeRequest{
			Gesture: domain.CrewChangeInstall, Version: view.Version, Mode: domain.CrewObserves, IsHeldBack: view.Record.IsHeldBack,
			HasClosedDocument: domain.HasClosedDocument(view.Version.Documents, sheet.DocumentTitles),
		})
	}
	sheet.Human, err = s.owners.GetOwnerHuman(ctx, editor.OwnerUserID)
	return sheet, err
}

func (s *Service) sheetCrew(ctx context.Context, caller domain.StructureCaller, crew domain.CrewAtWork, plan domain.StructurePlan) (domain.StructureSheetCrew, error) {
	shown := domain.StructureSheetCrew{Crew: crew, Plan: plan}
	var err error
	if shown.Holders, err = s.seats.ListSeatHolders(ctx, crew.ID); err != nil || caller.CrewID != crew.ID || caller.Seat == "" {
		return shown, err
	}
	shown.OwnSeat = caller.Seat
	under := plan.SeatsUnder(caller.Seat)
	if len(under) == 0 {
		return shown, nil
	}
	loads, err := s.seats.ListSeatLoads(ctx, crew.ID, under)
	if err != nil {
		return shown, err
	}
	for _, seat := range under {
		shown.Under = append(shown.Under, domain.StructureSeatLoad{Seat: seat, Holders: loads[seat]})
	}
	return shown, nil
}
