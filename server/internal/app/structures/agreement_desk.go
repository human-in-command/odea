package structures

import (
	"context"
	"fmt"
	"log/slog"

	"odea/server/internal/app/shared"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	structuresports "odea/server/internal/ports/structures"
)

var _ shared.AgreementDesk = (*AgreementDesk)(nil)

type keptGestureMaker interface {
	RepeatKeptGesture(ctx context.Context, kept domain.KeptGesture) (domain.MadeGesture, error)
}

type threadReader interface {
	CanReadThread(ctx context.Context, actor domain.Actor, threadID int64) (bool, error)
	LoadThread(ctx context.Context, threadID int64) (domain.Thread, error)
}

type AgreementDesk struct {
	txMgr      ports.TxManager
	agreements structuresports.AgreementRepository
	relays     structuresports.RelayRepository
	works      structuresports.CrewWorkRepository
	crews      structuresports.CrewRepository
	locks      structuresports.CrewLockRepository
	seats      structuresports.CrewSeatRepository
	callers    structuresports.CallerRepository
	messaging  keptGestureMaker
	launches   keptGestureMaker
	threads    threadReader
	clock      ports.Clock
	logger     *slog.Logger
}

func NewAgreementDesk(txMgr ports.TxManager, stores AgreementStores, clock ports.Clock, logger *slog.Logger) *AgreementDesk {
	return &AgreementDesk{
		txMgr: txMgr, agreements: stores.Agreements, relays: stores.Relays, works: stores.Works, crews: stores.Crews, locks: stores.Locks, seats: stores.Seats, callers: stores.Callers,
		clock: clock, logger: logger,
	}
}

func (desk *AgreementDesk) SetGestures(messaging, launches keptGestureMaker, threads threadReader) {
	desk.messaging, desk.launches, desk.threads = messaging, launches, threads
}

func (desk *AgreementDesk) AskAgreement(ctx context.Context, needed domain.NeededAgreement, kept domain.KeptGesture) error {
	request, err := kept.Stored()
	if err != nil {
		return err
	}
	agreement := domain.CrewAgreement{
		NeededAgreement: needed, Follows: kept.Follows, AskerSession: kept.Asker.SessionID, Request: request, State: domain.CrewAgreementPending, CreatedAt: desk.clock.Now().UTC(),
	}
	if err := desk.txMgr.WithinTx(ctx, func(txCtx context.Context) error {
		if _, err := desk.locks.LockCrew(txCtx, needed.OwnerUserID, needed.CrewID); err != nil {
			return err
		}
		waiting, err := desk.agreements.ListPendingAgreements(txCtx, needed.CrewID)
		if err != nil {
			return err
		}
		for _, other := range waiting {
			if other.IsSameAs(agreement) {
				agreement = other
				return nil
			}
		}
		if agreement.ID, err = desk.agreements.KeepAgreement(txCtx, agreement); err != nil {
			return err
		}
		return desk.signal(txCtx, agreement, kept)
	}); err != nil {
		return fmt.Errorf("ask an agreement in crew %d: %w", needed.CrewID, err)
	}
	return agreement.Waits()
}

func (desk *AgreementDesk) signal(ctx context.Context, agreement domain.CrewAgreement, kept domain.KeptGesture) error {
	if agreement.Approver.Party != domain.PlanPartySeat {
		return nil
	}
	sessionID, err := desk.relays.ChooseLeastLoaded(ctx, agreement.Approvers)
	if err != nil || sessionID == 0 {
		return err
	}
	return desk.seats.TellSession(ctx, sessionID, agreement.AskLine(kept.Asker.Address(), kept.Reason), agreement.CreatedAt)
}
