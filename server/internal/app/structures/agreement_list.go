package structures

import (
	"context"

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
			return nil, err
		}
		waiting = append(waiting, shown)
	}
	return waiting, nil
}

func (desk *AgreementDesk) agreementsFor(ctx context.Context, actor domain.Actor, editor domain.StructureEditor) ([]domain.CrewAgreement, error) {
	if editor.SessionID == nil {
		return desk.agreements.ListPendingOwnerAgreements(ctx, editor.OwnerUserID)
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
	shown.AskerReason, shown.ThreadSubject = kept.Reason, kept.Subject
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
	}
	if agreement.Thread == 0 {
		return shown, nil
	}
	isReadable, err := desk.threads.CanReadThread(ctx, actor, agreement.Thread)
	if err != nil || !isReadable {
		return shown, err
	}
	thread, err := desk.threads.LoadThread(ctx, agreement.Thread)
	shown.ThreadSubject = thread.Subject
	return shown, err
}
