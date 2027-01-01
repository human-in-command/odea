package structures

import (
	"context"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
	structuresports "odea/server/internal/ports/structures"
)

const crewRemovedBeforeAnswer = "The structure was removed from this crew before an answer. Do it again if it is still useful."

type agreementSettler struct {
	agreements structuresports.AgreementRepository
	relays     structuresports.RelayRepository
	clock      ports.Clock
}

func (settler agreementSettler) agreementsBefore(ctx context.Context, agreement domain.CrewAgreement) ([]domain.CrewAgreement, error) {
	var before []domain.CrewAgreement
	for follows := agreement.Follows; follows != 0; {
		earlier, err := settler.agreements.FindAgreement(ctx, follows)
		if err != nil {
			return nil, err
		}
		before, follows = append(before, earlier), earlier.Follows
	}
	return before, nil
}

func (settler agreementSettler) settle(ctx context.Context, agreement domain.CrewAgreement, before []domain.CrewAgreement) error {
	now := settler.clock.Now().UTC()
	if err := settler.agreements.SettleAgreement(ctx, agreement.WithoutRequest()); err != nil {
		return err
	}
	for _, earlier := range before {
		earlier.State, earlier.Made = domain.CrewAgreementMade, agreement.Made
		if agreement.State != domain.CrewAgreementMade {
			earlier.State, earlier.AnswerReason = domain.CrewAgreementNotMade, agreement.ReasonForOthers()
		}
		if err := settler.agreements.SettleAgreement(ctx, earlier.WithoutRequest()); err != nil {
			return err
		}
		if earlier.State == domain.CrewAgreementMade || earlier.AnsweredBySession == 0 {
			continue
		}
		if err := settler.relays.TellRelay(ctx, earlier.AnsweredBySession, earlier.AnswerLine(), now); err != nil {
			return err
		}
	}
	return settler.relays.TellRelay(ctx, agreement.AskerSession, agreement.AnswerLine(), now)
}

func (settler agreementSettler) dropPending(ctx context.Context, crewID int64) error {
	waiting, err := settler.agreements.ListPendingAgreements(ctx, crewID)
	if err != nil {
		return err
	}
	for _, agreement := range waiting {
		if agreement.State != domain.CrewAgreementPending {
			continue
		}
		before, err := settler.agreementsBefore(ctx, agreement)
		if err != nil {
			return err
		}
		agreement.State, agreement.AnswerReason = domain.CrewAgreementNotMade, crewRemovedBeforeAnswer
		agreement.AnsweredAt = settler.clock.Now().UTC()
		if err := settler.settle(ctx, agreement, before); err != nil {
			return err
		}
	}
	return nil
}

func (settler agreementSettler) raisePending(ctx context.Context, move domain.CrewMove) error {
	waiting, err := settler.agreements.ListPendingAgreements(ctx, move.Crew.ID)
	if err != nil {
		return err
	}
	for _, agreement := range waiting {
		approver := move.ApproverInstead(agreement.Approver)
		if agreement.State != domain.CrewAgreementPending || approver == agreement.Approver {
			continue
		}
		agreement.Approver = approver
		if err := settler.agreements.SettleAgreement(ctx, agreement); err != nil {
			return err
		}
	}
	return nil
}
