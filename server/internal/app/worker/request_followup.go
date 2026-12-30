package worker

import (
	"context"
	"errors"
	"fmt"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
	workerports "odea/server/internal/ports/worker"
)

func (s *Service) RunRequestFollowupTick(ctx context.Context) (int, error) {
	repo := s.stores.RequestFollowups
	if repo == nil {
		return 0, nil
	}
	now := s.clock.Now().UTC()
	var (
		sent          int
		errs          []error
		machineEvents []pendingMachineEvent
	)
	acquired, err := s.withTickLock(ctx, "request_followup", lockKeyRequestFollowup, func(lockCtx context.Context) error {
		releasedAt, err := repo.RequestFollowupReleasedAt(lockCtx)
		if err != nil {
			return err
		}
		candidates, err := repo.ListRequestFollowupCandidates(lockCtx, releasedAt)
		if err != nil {
			return err
		}
		presence, err := s.requestFollowupPresence(lockCtx, candidates)
		if err != nil {
			return err
		}
		for _, cand := range candidates {
			event, err := s.sendRequestFollowup(lockCtx, repo, cand, presence, releasedAt, now)
			if err != nil {
				errs = append(errs, fmt.Errorf("request followup of request status %d: %w", cand.StatusID, err))
				continue
			}
			if event != nil {
				sent++
				machineEvents = append(machineEvents, *event)
			}
		}
		return nil
	})
	s.publishMachineEvents(ctx, machineEvents, now)
	if err != nil || !acquired {
		return 0, err
	}
	return sent, errors.Join(errs...)
}

func (s *Service) sendRequestFollowup(
	ctx context.Context,
	repo workerports.RequestFollowupRepository,
	cand workerports.RequestFollowupCandidate,
	presence map[int64]ports.SessionPresence,
	releasedAt, now time.Time,
) (*pendingMachineEvent, error) {
	followup := requestFollowupCase(cand, presence, releasedAt, now)
	decision := domain.EvaluateRequestFollowup(followup)
	target, ok := requestFollowupTarget(cand, decision.Reason)
	if decision.Recipient == "" || !ok {
		return nil, nil
	}
	line := domain.RequestFollowupText(followup.Request, decision.Reason)
	var event *pendingMachineEvent
	err := s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		claimed, err := repo.ClaimRequestFollowupReminder(txCtx, cand.StatusID, decision.Reason.Role(), now)
		if err != nil || !claimed {
			return err
		}
		sessionID := target.SessionID
		breadcrumbID, err := s.stores.ThreadOutputs.InsertBreadcrumb(
			txCtx, target.AgentID, &sessionID, &cand.ThreadID, domain.BreadcrumbKindSignal, line, nil, now,
		)
		if err != nil {
			return err
		}
		event = &pendingMachineEvent{
			MachineID:    target.MachineID,
			DeliveryOnly: true,
			Event: domain.LiveBreadcrumbCreated{
				BreadcrumbID: breadcrumbID,
				SessionID:    &sessionID,
				ThreadID:     cand.ThreadID,
				ToAgentID:    target.AgentID,
			},
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return event, nil
}

func (s *Service) requestFollowupPresence(ctx context.Context, candidates []workerports.RequestFollowupCandidate) (map[int64]ports.SessionPresence, error) {
	ids := make([]int64, 0, 2*len(candidates))
	for _, cand := range candidates {
		ids = append(ids, cand.Holder.Target.SessionID)
		if cand.Successor != nil {
			ids = append(ids, cand.Successor.Target.SessionID)
		}
	}
	if len(ids) == 0 {
		return map[int64]ports.SessionPresence{}, nil
	}
	return s.ephemeral.GetPresences(ctx, ids)
}

func requestFollowupCase(
	cand workerports.RequestFollowupCandidate,
	presence map[int64]ports.SessionPresence,
	releasedAt, now time.Time,
) domain.RequestFollowupCase {
	followup := domain.RequestFollowupCase{
		Request: domain.RequestFollowupRequest{
			MessageID:  cand.MessageID,
			ThreadID:   cand.ThreadID,
			Requester:  cand.Requester.Address,
			Status:     domain.RequestFollowupStatusReceived,
			StatusAt:   cand.ReceivedAt,
			PostedAt:   cand.PostedAt,
			ThreadOpen: true,
			Replied:    cand.Replied,
		},
		Holder:     requestFollowupSession(cand.Holder, presence, now),
		RemindedTo: requestFollowupReminded(cand),
		Now:        now,
		ReleasedAt: releasedAt,
	}
	if cand.StartedAt != nil {
		followup.Request.Status = domain.RequestFollowupStatusInProgress
		followup.Request.StatusAt = *cand.StartedAt
	}
	if cand.ETAMinutes != nil {
		followup.Request.AnnouncedFor = time.Duration(*cand.ETAMinutes) * time.Minute
	}
	if cand.Successor != nil {
		successor := requestFollowupSession(*cand.Successor, presence, now)
		followup.Successor = &successor
	}
	return followup
}

func requestFollowupSession(
	facts workerports.RequestFollowupSessionFacts,
	presence map[int64]ports.SessionPresence,
	now time.Time,
) domain.RequestFollowupSession {
	session := domain.RequestFollowupSession{
		Address:           facts.Target.Address,
		State:             domain.RequestFollowupSessionStateAtRest,
		HumanCardAnswered: facts.HumanCardAnswered,
	}
	pres, seen := presence[facts.Target.SessionID]
	switch {
	case facts.Hibernated:
		session.State = domain.RequestFollowupSessionStateAsleep
	case facts.Ended:
		session.State = domain.RequestFollowupSessionStateEnded
	case seen && domain.SessionPresenceIsInTurn(pres.InTurn, pres.ActivityState, pres.PulseState):
		session.State = domain.RequestFollowupSessionStateWorking
	case seen && pres.LastBusyAt != nil && !pres.LastBusyAt.After(now):
		session.RestSince = *pres.LastBusyAt
	}
	return session
}

func requestFollowupReminded(cand workerports.RequestFollowupCandidate) []string {
	var reminded []string
	if cand.HolderReminded {
		reminded = append(reminded, cand.Holder.Target.Address)
		if cand.Successor != nil {
			reminded = append(reminded, cand.Successor.Target.Address)
		}
	}
	if cand.RequesterReminded {
		reminded = append(reminded, cand.Requester.Address)
	}
	return reminded
}

func requestFollowupTarget(cand workerports.RequestFollowupCandidate, reason domain.RequestFollowupReason) (workerports.RequestFollowupTarget, bool) {
	var target workerports.RequestFollowupTarget
	switch {
	case reason == domain.RequestFollowupReasonRequesterOrphaned:
		target = cand.Requester
	case reason == domain.RequestFollowupReasonSuccessorTakeover && cand.Successor != nil:
		target = cand.Successor.Target
	default:
		target = cand.Holder.Target
	}
	return target, target.SessionID != 0
}
