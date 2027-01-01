package structures

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"odea/server/internal/domain"
)

const endedAsker = "a session that has ended"

func (desk *AgreementDesk) wentUpFrom(ctx context.Context, waiting domain.CrewAgreement, approver domain.CrewMember) (bool, error) {
	if waiting.Approver == approver {
		return false, nil
	}
	waits, err := desk.waits.ListAgreementWaits(ctx, waiting.CrewID)
	return slices.ContainsFunc(waits, func(wait domain.AgreementWait) bool {
		return wait.Agreement.ID == waiting.ID && wait.HasLeft(approver)
	}), err
}

func (desk *AgreementDesk) FollowAgreements(ctx context.Context, work domain.CrewWork) (int, error) {
	waits, err := desk.waits.ListAgreementWaits(ctx, work.CrewID)
	if err != nil || len(waits) == 0 {
		return 0, err
	}
	pauses, err := desk.waits.ListSeatPauses(ctx, work.CrewID)
	if err != nil {
		return 0, err
	}
	var failures []error
	followed := 0
	for _, wait := range waits {
		followup := work.FollowAgreement(wait.PausedBy(pauses), desk.clock.Now().UTC())
		if !followup.IsNeeded() {
			continue
		}
		isDone := false
		if err := desk.txMgr.WithinTx(ctx, func(txCtx context.Context) error {
			var err error
			isDone, err = desk.followAgreement(txCtx, work, wait.Agreement.Approver, followup)
			return err
		}); err != nil {
			failures = append(failures, fmt.Errorf("follow agreement %d: %w", wait.Agreement.ID, err))
			continue
		}
		if isDone {
			followed++
		}
	}
	return followed, errors.Join(failures...)
}

func (desk *AgreementDesk) followAgreement(ctx context.Context, work domain.CrewWork, asked domain.CrewMember, followup domain.AgreementFollowup) (bool, error) {
	seen := followup.Wait.Agreement
	if _, err := desk.locks.LockCrew(ctx, seen.OwnerUserID, seen.CrewID); err != nil {
		return false, err
	}
	agreement, err := desk.agreements.LockAgreement(ctx, seen.ID)
	if err != nil || agreement.State != domain.CrewAgreementPending || agreement.Approver != asked {
		return false, err
	}
	if followup.Step == domain.SeatWaitMoveUp {
		agreement.Approver = followup.Approver
		if err := desk.agreements.SettleAgreement(ctx, agreement); err != nil {
			return false, err
		}
	}
	followup.Wait.Agreement = agreement
	from, _ := work.Situation.Plan.SeatOf(asked.Seat)
	return true, desk.tellFollowup(ctx, followup, from)
}

func (desk *AgreementDesk) tellFollowup(ctx context.Context, followup domain.AgreementFollowup, from domain.Seat) error {
	now, agreement := desk.clock.Now().UTC(), followup.Wait.Agreement
	sessionID, err := desk.relays.ChooseLeastLoaded(ctx, followup.Tell)
	if err != nil {
		return err
	}
	if sessionID != 0 {
		told, err := desk.callers.GetStructureCaller(ctx, agreement.OwnerUserID, sessionID)
		if err != nil {
			return err
		}
		if !slices.Contains(followup.Wait.Told, told.Lineage) {
			followup.Wait.Told = append(slices.Clone(followup.Wait.Told), told.Lineage)
		}
		ask, err := desk.askLine(ctx, agreement, sessionID)
		if err != nil {
			return err
		}
		if err := desk.seats.TellSession(ctx, sessionID, followup.LineToApprover(from, ask), now); err != nil {
			return err
		}
	}
	if err := desk.waits.SaveAgreementWait(ctx, followup.Wait); err != nil || followup.Step != domain.SeatWaitMoveUp {
		return err
	}
	if err := desk.relays.TellRelay(ctx, agreement.AskerSession, followup.LineToAsker(from), now); err != nil {
		return err
	}
	formerID, err := desk.relays.ChooseLeastLoaded(ctx, followup.Former)
	if err != nil || formerID == 0 {
		return err
	}
	return desk.seats.TellSession(ctx, formerID, followup.LineToFormer(), now)
}

func (desk *AgreementDesk) askLine(ctx context.Context, agreement domain.CrewAgreement, sessionID int64) (string, error) {
	kept, err := domain.ReadKeptGesture(agreement.Request)
	if err != nil {
		return "", err
	}
	asker, isPresent, err := desk.relays.ReadRelayActor(ctx, agreement.AskerSession)
	if err != nil {
		return "", err
	}
	address := endedAsker
	if isPresent {
		address = asker.Address()
	}
	isReader, err := desk.isReader(ctx, sessionID, agreement.Thread)
	return agreement.AskLine(address, kept.Reason, isReader), err
}
