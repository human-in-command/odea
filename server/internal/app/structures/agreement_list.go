package structures

import (
	"context"
	"log/slog"

	"odea/server/internal/domain"
)

func (desk *AgreementDesk) ListWaitingAgreements(ctx context.Context, actor domain.Actor) ([]domain.WaitingAgreement, error) {
	if desk == nil {
		return nil, nil
	}
	editor, refusal := domain.StructureEditorOf(actor)
	if refusal != nil {
		return nil, refusal
	}
	agreements, err := desk.agreementsFor(ctx, actor, editor)
	if err != nil {
		return nil, err
	}
	waiting := make([]domain.WaitingAgreement, 0, len(agreements))
	for _, agreement := range agreements {
		shown, err := desk.describe(ctx, actor, agreement)
		if err != nil {
			desk.logUnreadable(ctx, "agreement_id", agreement.ID, err)
			continue
		}
		waiting = append(waiting, shown)
	}
	return waiting, nil
}

func (desk *AgreementDesk) logUnreadable(ctx context.Context, name string, number int64, err error) {
	desk.logger.ErrorContext(ctx, "an agreement that waits could not be read", slog.Int64(name, number), slog.Any("error", err))
}

func (desk *AgreementDesk) ownerAgreements(ctx context.Context, ownerUserID int64) ([]domain.CrewAgreement, error) {
	pending, err := desk.agreements.ListPendingOwnerAgreements(ctx, ownerUserID)
	if err != nil {
		return nil, err
	}
	works := map[int64]domain.CrewWork{}
	var mine []domain.CrewAgreement
	for _, agreement := range pending {
		work, isRead := works[agreement.CrewID]
		if !isRead {
			if work, _, err = desk.works.ReadCrewWork(ctx, agreement.CrewID, domain.AskedGesture{}); err != nil {
				desk.logUnreadable(ctx, "crew_id", agreement.CrewID, err)
			}
			works[agreement.CrewID] = work
		}
		if agreement.Approver = work.ApproverOf(agreement); agreement.Approver.Party == domain.PlanPartyOwner {
			mine = append(mine, agreement)
		}
	}
	return mine, nil
}

func (desk *AgreementDesk) agreementsFor(ctx context.Context, actor domain.Actor, editor domain.StructureEditor) ([]domain.CrewAgreement, error) {
	if editor.SessionID == nil {
		return desk.ownerAgreements(ctx, editor.OwnerUserID)
	}
	caller, err := desk.callers.GetStructureCaller(ctx, editor.OwnerUserID, *editor.SessionID)
	if err != nil || caller.CrewID == 0 {
		return nil, err
	}
	pending, err := desk.agreements.ListPendingAgreements(ctx, caller.CrewID)
	if err != nil || len(pending) == 0 {
		return nil, err
	}
	work, _, err := desk.works.ReadCrewWork(ctx, caller.CrewID, domain.AskedGesture{})
	if err != nil {
		return nil, err
	}
	var mine []domain.CrewAgreement
	for _, agreement := range pending {
		if work.CheckAgreementAnswer(agreement, actor, caller.Lineage) == nil {
			agreement.Approver = work.ApproverOf(agreement)
			mine = append(mine, agreement)
		}
	}
	return mine, nil
}

func (desk *AgreementDesk) describe(ctx context.Context, actor domain.Actor, agreement domain.CrewAgreement) (domain.WaitingAgreement, error) {
	shown := domain.WaitingAgreement{CrewAgreement: agreement}
	kept, err := domain.ReadKeptGesture(agreement.Request)
	if err != nil {
		return shown, err
	}
	shown.AskerReason, shown.Targets = kept.Reason, kept.Targets
	crew, err := desk.crews.GetCrew(ctx, agreement.OwnerUserID, agreement.CrewID)
	if err != nil {
		return shown, err
	}
	shown.CrewName = crew.Name
	asker, isPresent, err := desk.relays.ReadRelayActor(ctx, agreement.AskerSession)
	if err != nil {
		return shown, err
	}
	if isPresent {
		shown.AskedBy = asker.Address()
		shown.AskerRole = asker.SessionRole
	}
	if len(kept.Targets) > 0 {
		roles, err := desk.relays.ReadSessionRolesByAddress(ctx, agreement.OwnerUserID, kept.Targets)
		if err != nil {
			return shown, err
		}
		if len(roles) > 0 {
			targetRoles := make([]string, len(kept.Targets))
			hasRole := false
			for i, addr := range kept.Targets {
				if role := roles[addr]; role != "" {
					targetRoles[i] = role
					hasRole = true
				}
			}
			if hasRole {
				shown.TargetRoles = targetRoles
			}
		}
	}
	if agreement.Thread == 0 {
		shown.ThreadSubject = kept.Subject
		return shown, nil
	}
	isReadable, err := desk.threads.CanReadThread(ctx, actor, agreement.Thread)
	if err != nil || !isReadable {
		return shown, err
	}
	thread, err := desk.threads.LoadThread(ctx, agreement.Thread)
	shown.ThreadSubject, shown.IsReader = thread.Subject, true
	shown.NewSubject, shown.NewGoal = kept.NewName, kept.NewGoal
	return shown, err
}
