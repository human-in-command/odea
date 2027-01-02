package structures

import (
	"context"
	"errors"
	"slices"
	"time"

	"odea/server/internal/app/shared"
	"odea/server/internal/domain"
)

func (s *Service) ReadThreadLinkCard(ctx context.Context, actor domain.Actor, crewID int64, key domain.PlanThreadKey, threadID int64) (domain.ThreadLinkCard, error) {
	if refusal := domain.CheckThreadLinkedByOwner(actor); refusal != nil {
		return domain.ThreadLinkCard{}, refusal
	}
	crew, err := s.crews.GetCrew(ctx, actor.UserID, crewID)
	if err != nil {
		return domain.ThreadLinkCard{}, err
	}
	version, err := s.versions.GetStructureVersion(ctx, actor.UserID, crew.StructureID, crew.Version)
	if err != nil {
		return domain.ThreadLinkCard{}, err
	}
	return s.threadLinkCard(ctx, actor.UserID, crew, version.Plan, key, threadID)
}

func (s *Service) LinkThread(ctx context.Context, actor domain.Actor, crewID int64, key domain.PlanThreadKey, approval domain.ThreadLinkApproval) (StructureView, error) {
	if refusal := domain.CheckThreadLinkedByOwner(actor); refusal != nil {
		return StructureView{}, refusal
	}
	var structureID int64
	var replaced *domain.ReplacedThread
	if err := s.txMgr.WithinTx(ctx, func(txCtx context.Context) error {
		crew, err := s.lockCrew(txCtx, actor.UserID, crewID, 0)
		if err != nil {
			return err
		}
		structureID = crew.StructureID
		version, err := s.versions.GetStructureVersion(txCtx, actor.UserID, crew.StructureID, crew.Version)
		if err != nil {
			return err
		}
		if err := s.threadLinks.LockThreadToLink(txCtx, actor.UserID, approval.ThreadID); err != nil {
			return threadToLinkRefusal(err, approval.ThreadID)
		}
		if err := s.lockReplacedThread(txCtx, actor.UserID, crewID, key); err != nil {
			return err
		}
		card, err := s.threadLinkCard(txCtx, actor.UserID, crew.Crew, version.Plan, key, approval.ThreadID)
		if err != nil {
			return err
		}
		if refusal := card.CheckApproval(approval); refusal != nil {
			return refusal
		}
		replaced = card.Replaced
		return s.applyThreadLink(txCtx, actor.UserID, crew.Crew, version, card)
	}); err != nil {
		return StructureView{}, err
	}
	s.tellThreadClosed(ctx, actor.UserID, replaced)
	return s.tellAndView(ctx, domain.StructureEditor{OwnerUserID: actor.UserID}, domain.StructureVersion{StructureID: structureID}, nil)
}

func (s *Service) lockReplacedThread(ctx context.Context, ownerUserID, crewID int64, key domain.PlanThreadKey) error {
	standing, err := s.threads.ListStandingThreads(ctx, crewID)
	if err != nil {
		return err
	}
	for _, origin := range standing {
		if origin.Key == key {
			return s.threadLinks.LockThreadToLink(ctx, ownerUserID, origin.ThreadID)
		}
	}
	return nil
}

func (s *Service) tellThreadClosed(ctx context.Context, ownerUserID int64, replaced *domain.ReplacedThread) {
	if replaced == nil || !replaced.Closes {
		return
	}
	live := domain.LiveThreadStateChanged{ThreadID: replaced.ID, State: domain.ThreadStateClosed}
	shared.PublishUserEvent(ctx, s.bus, s.clock, ownerUserID, live)
	shared.PublishThreadEvent(ctx, s.bus, s.clock, replaced.ID, live)
}

func (s *Service) threadLinkCard(ctx context.Context, ownerUserID int64, crew domain.Crew, plan domain.StructurePlan,
	key domain.PlanThreadKey, threadID int64,
) (domain.ThreadLinkCard, error) {
	if _, planned := plan.StandingThread(key); !planned {
		return domain.ThreadLinkCard{}, domain.ThreadNotOfCrew(key)
	}
	found, err := s.threadLinks.FindThreadToLink(ctx, ownerUserID, threadID)
	if err != nil {
		return domain.ThreadLinkCard{}, threadToLinkRefusal(err, threadID)
	}
	if refusal := found.Check(ownerUserID); refusal != nil {
		return domain.ThreadLinkCard{}, refusal
	}
	people, err := s.threadLinks.ListThreadLinkPeople(ctx, crew.ID, threadID)
	if err != nil {
		return domain.ThreadLinkCard{}, err
	}
	card := found.CardFor(crew, plan, key, people)
	standing, err := s.threads.ListStandingThreads(ctx, crew.ID)
	if err != nil {
		return domain.ThreadLinkCard{}, err
	}
	index := slices.IndexFunc(standing, func(origin domain.CrewThreadOrigin) bool { return origin.Key == key })
	if index < 0 {
		return card, nil
	}
	replaced, err := s.threadLinks.FindReplacedThread(ctx, standing[index].ThreadID)
	card.Replaced = &replaced
	return card, err
}

func (s *Service) applyThreadLink(ctx context.Context, ownerUserID int64, crew domain.Crew, version domain.StructureVersion, card domain.ThreadLinkCard) error {
	now := s.clock.Now()
	thread, planned := version.Plan.StandingThread(card.Key)
	if !planned {
		return domain.ThreadNotOfCrew(card.Key)
	}
	if card.Replaced != nil {
		if err := s.transferReplacedThreadPlanWakeups(ctx, crew, version, card, thread, now); err != nil {
			return err
		}
	}
	if err := s.threadLinks.LinkThread(ctx, domain.ThreadLink{
		ThreadID: card.ThreadID, CrewID: crew.ID, StructureID: crew.StructureID, Version: crew.Version, Key: card.Key,
		IsReservedToOwner: thread.HasOwnerPresent(), Readers: card.PastReaders(), Replaced: card.Replaced,
	}, now); err != nil {
		return err
	}
	if thread.HasOwnerPresent() {
		if err := s.threadEntries.EnterOwner(ctx, card.ThreadID, ownerUserID, now); err != nil {
			return err
		}
	}
	seated, err := s.seats.ListSeatSessions(ctx, crew.ID)
	if err != nil {
		return err
	}
	if err := s.enterSeats(ctx, card.ThreadID, thread.PresentSeats(), seated, now); err != nil {
		return err
	}
	return s.settleStandingThreads(ctx, ownerUserID, crew, version.Plan, version)
}

func (s *Service) transferReplacedThreadPlanWakeups(ctx context.Context, crew domain.Crew, version domain.StructureVersion,
	card domain.ThreadLinkCard, thread domain.PlanThread, now time.Time,
) error {
	if s.planWakeups == nil {
		return nil
	}
	replaced, err := s.planWakeups.ListPlanWakeups(ctx, card.Replaced.ID)
	if err != nil {
		return err
	}
	if err := s.planWakeups.StopCrewThreadWakeups(ctx, []int64{card.Replaced.ID}, "plan_changed", now); err != nil {
		return err
	}
	transferred := domain.TransferPlanWakeups(crew.ID, card.ThreadID, crew.Name, replaced, thread.Wakeups, now, s.location)
	origin := domain.CrewThreadOrigin{
		ThreadID: card.ThreadID, CrewID: crew.ID, StructureID: version.StructureID, Version: version.Number,
		Kind: domain.StructureObjectThread, Key: card.Key,
	}
	return s.planWakeups.CreatePlanWakeups(ctx, origin, transferred)
}

func threadToLinkRefusal(err error, threadID int64) error {
	if errors.Is(err, domain.ErrNotFound) {
		return domain.ThreadToLinkNotFound(threadID)
	}
	return err
}
