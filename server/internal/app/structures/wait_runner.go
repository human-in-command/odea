package structures

import (
	"context"
	"errors"
	"fmt"
	"time"

	"odea/server/internal/domain"
)

const seatStopRetryAfter = 10 * time.Minute

func (s *Service) RunWaitingChanges(ctx context.Context) (int, error) {
	waiting, err := s.waiting.ListWaitingChanges(ctx)
	if err != nil {
		return 0, err
	}
	var failures []error
	moved := 0
	for _, change := range waiting {
		hasMoved, err := s.advance(ctx, change)
		if err != nil && !isSettledMeanwhile(err) {
			failures = append(failures, fmt.Errorf("the change %d that waits in crew %d: %w", change.ChangeID, change.CrewID, err))
		}
		if hasMoved && err == nil {
			moved++
			s.tellScreens(ctx, change.OwnerUserID)
		}
	}
	stopped, err := s.stopLeavingSessions(ctx)
	return moved + stopped, errors.Join(append(failures, err)...)
}

func isSettledMeanwhile(err error) bool {
	var refusal *domain.Refusal
	return errors.Is(err, domain.ErrNotFound) || errors.As(err, &refusal)
}

func (s *Service) advance(ctx context.Context, change domain.WaitingCrewChange) (bool, error) {
	crew, err := s.crews.GetCrewAtWork(ctx, change.OwnerUserID, change.CrewID)
	if err != nil {
		return false, err
	}
	seen, err := s.waitIn(ctx, change.OwnerUserID, crew)
	if err != nil || seen == nil {
		return false, err
	}
	if !seen.wait.IsOver() && len(seen.wait.PlacesToAsk()) == 0 {
		return s.followReady(ctx, change, *seen)
	}
	var missed []domain.MissedWakeupNotice
	var resumed *resumedCrewNotice
	err = s.txMgr.WithinTx(ctx, func(txCtx context.Context) error {
		held, err := s.lockWait(txCtx, change.OwnerUserID, change.CrewID)
		if err != nil {
			return err
		}
		if held.wait.IsOver() {
			missed, resumed, err = s.finish(txCtx, change.OwnerUserID, *held)
			return err
		}
		return s.askSeats(txCtx, held.waiting.ChangeID, held.wait)
	})
	if err == nil {
		publishMissedWakeups(ctx, s.bus, s.clock, change.OwnerUserID, missed)
		if resumed != nil {
			s.tellResumedCrews(ctx, []resumedCrewNotice{*resumed}, s.clock.Now().UTC())
		}
	}
	return true, err
}

func (s *Service) stopLeavingSessions(ctx context.Context) (int, error) {
	if s.stopper == nil {
		return 0, nil
	}
	leaving, err := s.places.ListStoppingSessions(ctx, s.clock.Now().Add(-seatStopRetryAfter))
	if err != nil {
		return 0, err
	}
	var failures []error
	stopped := 0
	for _, session := range leaving {
		err := s.stopper.StopSeatSession(ctx, session)
		if err != nil && isSettledMeanwhile(err) {
			continue
		}
		if err != nil {
			failures = append(failures, fmt.Errorf("stop session %d, whose seat left the plan: %w", session.SessionID, err))
			continue
		}
		stopped++
	}
	return stopped, errors.Join(failures...)
}
