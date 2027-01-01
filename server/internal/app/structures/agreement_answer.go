package structures

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	"odea/server/internal/domain"
)

func (desk *AgreementDesk) AnswerAgreement(ctx context.Context, actor domain.Actor, agreementID int64, answer domain.AgreementAnswer) (domain.CrewAgreement, error) {
	if refusal := answer.Check(); refusal != nil {
		return domain.CrewAgreement{}, refusal
	}
	found, err := desk.agreements.FindAgreement(ctx, agreementID)
	if err != nil {
		return domain.CrewAgreement{}, err
	}
	if found.OwnerUserID != actor.UserID {
		return domain.CrewAgreement{}, fmt.Errorf("agreement %d: %w", agreementID, domain.ErrNotFound)
	}
	var agreement domain.CrewAgreement
	var asker domain.Actor
	if err := desk.txMgr.WithinTx(ctx, func(txCtx context.Context) error {
		var err error
		agreement, asker, err = desk.decide(txCtx, actor, found, answer)
		return err
	}); err != nil {
		return domain.CrewAgreement{}, err
	}
	if agreement.State != domain.CrewAgreementAccepted {
		return agreement, nil
	}
	return desk.makeAgreed(context.WithoutCancel(ctx), agreement, asker)
}

func (desk *AgreementDesk) decide(ctx context.Context, actor domain.Actor, found domain.CrewAgreement, answer domain.AgreementAnswer) (domain.CrewAgreement, domain.Actor, error) {
	if _, err := desk.locks.LockCrew(ctx, found.OwnerUserID, found.CrewID); err != nil {
		return found, domain.Actor{}, err
	}
	agreement, err := desk.agreements.LockAgreement(ctx, found.ID)
	if err != nil {
		return found, domain.Actor{}, err
	}
	lineage, err := desk.lineageOf(ctx, actor)
	if err != nil {
		return agreement, domain.Actor{}, err
	}
	work, _, err := desk.works.ReadCrewWork(ctx, agreement.CrewID, domain.AskedGesture{Kind: agreement.Gesture})
	if err != nil {
		return agreement, domain.Actor{}, err
	}
	if refusal := work.CheckAgreementAnswer(agreement, actor, lineage); refusal != nil {
		return agreement, domain.Actor{}, refusal
	}
	asker, isPresent, err := desk.relays.ReadRelayActor(ctx, agreement.AskerSession)
	if err != nil {
		return agreement, domain.Actor{}, err
	}
	agreement.AnswerReason, agreement.AnsweredAt = strings.TrimSpace(answer.Reason), desk.clock.Now().UTC()
	agreement.AnsweredBySession = actor.SessionID
	if actor.SessionID == 0 {
		agreement.AnsweredByUser = actor.UserID
	}
	switch {
	case !answer.IsAccepted:
		agreement.State = domain.CrewAgreementRefused
	case !isPresent:
		agreement.State, agreement.AnswerReason = domain.CrewAgreementNotMade, "The one who asked has ended, and nobody took over."
	default:
		agreement.State = domain.CrewAgreementAccepted
	}
	if err := desk.agreements.SettleAgreement(ctx, agreement); err != nil || agreement.State != domain.CrewAgreementRefused {
		return agreement, asker, err
	}
	return agreement, asker, desk.seats.TellSession(ctx, agreement.AskerSession, agreement.AnswerLine(), agreement.AnsweredAt)
}

func (desk *AgreementDesk) makeAgreed(ctx context.Context, agreement domain.CrewAgreement, asker domain.Actor) (domain.CrewAgreement, error) {
	made, err := desk.repeat(ctx, agreement, asker)
	agreement.State, agreement.Made = domain.CrewAgreementMade, made
	if err != nil {
		agreement.State = domain.CrewAgreementNotMade
		agreement.AnswerReason = "Odea could not do it: try it again later."
		var refusal *domain.Refusal
		if errors.As(err, &refusal) {
			agreement.AnswerReason = strings.TrimSpace(refusal.Why + " " + refusal.WhatToDo)
		}
		desk.logger.WarnContext(ctx, "an agreed gesture was not made", slog.Int64("agreement_id", agreement.ID), slog.Any("error", err))
	}
	return agreement, desk.txMgr.WithinTx(ctx, func(txCtx context.Context) error {
		if err := desk.agreements.SettleAgreement(txCtx, agreement); err != nil {
			return err
		}
		return desk.seats.TellSession(txCtx, agreement.AskerSession, agreement.AnswerLine(), desk.clock.Now().UTC())
	})
}

func (desk *AgreementDesk) repeat(ctx context.Context, agreement domain.CrewAgreement, asker domain.Actor) (domain.MadeGesture, error) {
	kept, err := domain.ReadKeptGesture(agreement.Request)
	if err != nil {
		return domain.MadeGesture{}, err
	}
	kept.Asker, kept.AgreementID = asker, agreement.ID
	if kept.Call == domain.KeptCallLaunchSession {
		return desk.launches.RepeatKeptGesture(ctx, kept)
	}
	return desk.messaging.RepeatKeptGesture(ctx, kept)
}

func (desk *AgreementDesk) lineageOf(ctx context.Context, actor domain.Actor) (int64, error) {
	if actor.Kind != domain.ActorSession {
		return 0, nil
	}
	caller, err := desk.callers.GetStructureCaller(ctx, actor.UserID, actor.SessionID)
	return caller.Lineage, err
}
