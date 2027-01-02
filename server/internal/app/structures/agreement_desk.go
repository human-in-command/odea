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
	settler    agreementSettler
	txMgr      ports.TxManager
	agreements structuresports.AgreementRepository
	waits      structuresports.AgreementWaitRepository
	relays     structuresports.RelayRepository
	works      structuresports.CrewWorkRepository
	crews      structuresports.CrewRepository
	locks      structuresports.CrewLockRepository
	seats      structuresports.CrewSeatRepository
	callers    structuresports.CallerRepository
	messaging  keptGestureMaker
	launches   keptGestureMaker
	threads    threadReader
	names      ports.PublicAgentNameResolver
	clock      ports.Clock
	logger     *slog.Logger
}

func NewAgreementDesk(txMgr ports.TxManager, stores AgreementStores, clock ports.Clock, logger *slog.Logger) *AgreementDesk {
	return &AgreementDesk{
		settler: agreementSettler{agreements: stores.Agreements, relays: stores.Relays, clock: clock},
		txMgr:   txMgr, agreements: stores.Agreements, waits: stores.Waits, relays: stores.Relays, works: stores.Works, crews: stores.Crews, locks: stores.Locks, seats: stores.Seats, callers: stores.Callers, names: stores.Names,
		clock: clock, logger: logger,
	}
}

func (desk *AgreementDesk) SetGestures(messaging, launches keptGestureMaker, threads threadReader) {
	desk.messaging, desk.launches, desk.threads = messaging, launches, threads
}

func (desk *AgreementDesk) AskAgreement(ctx context.Context, needed domain.NeededAgreement, kept domain.KeptGesture) error {
	kept.Targets = desk.nameTargets(ctx, needed.Targets)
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
				asked := agreement
				agreement = other
				return desk.askAgain(txCtx, &agreement, asked, kept)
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

func (desk *AgreementDesk) nameTargets(ctx context.Context, targets []domain.AgreementTarget) []string {
	var foreign []int64
	sessions := map[int64]int64{}
	for _, target := range targets {
		if target.IsForeign {
			foreign = append(foreign, target.Asked.Agent)
			if target.Asked.Session != 0 {
				sessions[target.Asked.Agent] = target.Asked.Session
			}
		}
	}
	var public map[int64]domain.PublicAgentName
	if len(foreign) > 0 {
		public = desk.names.ResolvePublicAgentNames(ctx, foreign, sessions)
	}
	var shown []string
	for _, target := range targets {
		name := target.Address
		if target.IsForeign {
			if name = public[target.Asked.Agent].Name; name == "" {
				name = domain.ResolvePublicAgentName(domain.PublicAgentNameInput{}).Name
			}
		}
		shown = append(shown, name)
	}
	return shown
}

func (desk *AgreementDesk) askAgain(ctx context.Context, waiting *domain.CrewAgreement, asked domain.CrewAgreement, kept domain.KeptGesture) error {
	wentUp, err := desk.wentUpFrom(ctx, *waiting, asked.Approver)
	if err != nil {
		return err
	}
	if wentUp {
		asked.Approver, asked.Approvers = waiting.Approver, waiting.Approvers
	}
	hasNewApprover := waiting.Approver != asked.Approver
	if waiting.State != domain.CrewAgreementPending || (!hasNewApprover && waiting.Request == asked.Request) {
		return nil
	}
	waiting.Approver, waiting.Approvers, waiting.Request = asked.Approver, asked.Approvers, asked.Request
	if err := desk.agreements.SettleAgreement(ctx, *waiting); err != nil {
		return err
	}
	if !hasNewApprover {
		return nil
	}
	return desk.signal(ctx, *waiting, kept)
}

func (desk *AgreementDesk) signal(ctx context.Context, agreement domain.CrewAgreement, kept domain.KeptGesture) error {
	if agreement.Approver.Party != domain.PlanPartySeat {
		return nil
	}
	sessionID, err := desk.relays.ChooseLeastLoaded(ctx, agreement.Approvers)
	if err != nil || sessionID == 0 {
		return err
	}
	isReader, err := desk.isReader(ctx, sessionID, agreement.Thread)
	if err != nil {
		return err
	}
	told, err := desk.callers.GetStructureCaller(ctx, agreement.OwnerUserID, sessionID)
	if err != nil {
		return err
	}
	now := desk.clock.Now().UTC()
	if err := desk.waits.SaveAgreementWait(ctx, domain.NewAgreementWait(agreement, now, told.Lineage)); err != nil {
		return err
	}
	return desk.seats.TellSession(ctx, sessionID, agreement.AskLine(kept.Asker.Address(), kept.Reason, isReader), now)
}

func (desk *AgreementDesk) isReader(ctx context.Context, sessionID, threadID int64) (bool, error) {
	if threadID == 0 {
		return false, nil
	}
	approver, isPresent, err := desk.relays.ReadRelayActor(ctx, sessionID)
	if err != nil || !isPresent {
		return false, err
	}
	return desk.threads.CanReadThread(ctx, approver, threadID)
}
