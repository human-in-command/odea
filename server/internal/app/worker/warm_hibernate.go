package worker

import (
	"context"
	"log/slog"
	"time"

	handoffapp "odea/server/internal/app/handoff"
	"odea/server/internal/domain"
	workerports "odea/server/internal/ports/worker"
)

// DefaultWarmHibernateBatchLimit bounds how many idle sessions are asked to
// hibernate in a single 60-second tick so enabling warm hibernation or deploying
// a fix smooths any backlog wave over a few ticks instead of spiking at once.
const DefaultWarmHibernateBatchLimit = 3

// Hibernation handoffs are requested while the prompt cache is still warm.
func (s *Service) RunWarmHibernateTick(ctx context.Context) (int, error) {
	if s.warmHibernate == nil {
		return 0, nil
	}
	var triggered int
	now := s.clock.Now().UTC()
	batchLimit := s.cfg.WarmHibernateBatchLimit

	acquired, err := s.withTickLock(ctx, "warm_hibernate", lockKeyWarmHibernate, func(lockCtx context.Context) error {
		candidates, err := s.stores.WarmHibernate.ListWarmHibernateCandidates(lockCtx)
		if err != nil {
			return err
		}
		var deliveryStates map[int64]domain.DeliverySessionState
		if len(candidates) > 0 {
			ids := make([]int64, 0, len(candidates))
			for _, row := range candidates {
				ids = append(ids, row.SessionID)
			}
			if deliveryStates, err = s.deliveryStates.GetDeliverySessionStates(lockCtx, ids); err != nil {
				return err
			}
		}
		for _, row := range candidates {
			if batchLimit > 0 && triggered >= batchLimit {
				break
			}
			skipReason := "delivery_unavailable"
			if st, ok := deliveryStates[row.SessionID]; ok {
				skipReason = domain.WarmHibernateDeliverySkipReason(st)
			}
			if s.evaluateAndTriggerWarmHibernate(lockCtx, row, skipReason, now) {
				triggered++
			}
		}
		if woken, wakeErr := s.warmHibernate.RetryWaitingHibernatedHandoffs(lockCtx); wakeErr != nil {
			s.logger.Warn("retry waiting hibernated handoffs failed", slog.String("error", wakeErr.Error()))
		} else {
			triggered += woken
		}
		return nil
	})
	if err != nil || !acquired {
		return 0, err
	}
	return triggered, nil
}

func (s *Service) evaluateAndTriggerWarmHibernate(ctx context.Context, row workerports.WarmHibernateCandidateRow, deliverySkipReason string, now time.Time) bool {
	inTurn := false
	if s.ephemeral != nil {
		pres, pErr := s.ephemeral.GetPresence(ctx, row.SessionID)
		if pErr != nil {
			if s.logger != nil {
				s.logger.Warn("warm hibernate: presence read failed, skipping pass",
					slog.Int64("session_id", row.SessionID),
					slog.String("error", pErr.Error()),
				)
			}
			return false
		}
		if pres != nil {
			if domain.SessionPresenceIsInTurn(pres.InTurn, pres.ActivityState, pres.PulseState) {
				inTurn = true
			}
		}
	}
	lastActivity := row.StartedAt
	if row.LastMessageAt != nil && row.LastMessageAt.After(lastActivity) {
		lastActivity = *row.LastMessageAt
	}
	if row.LastActivityMinute != nil && row.LastActivityMinute.After(lastActivity) {
		lastActivity = *row.LastActivityMinute
	}

	dec := domain.EvaluateWarmHibernate(row.Settings, domain.WarmHibernateCandidate{
		SessionID:                row.SessionID,
		SessionEnded:             row.SessionEnded,
		LaunchedByAgora:          row.LaunchedByAgora,
		HasActiveHandoff:         row.HasActiveHandoff,
		AlreadyRelayed:           row.AlreadyRelayed,
		HasPendingTerminate:      row.HasPendingTerminate,
		HasOpenThread:            row.HasOpenThread,
		InTurn:                   inTurn,
		DeliverySkipReason:       deliverySkipReason,
		AbandonedHibernateCount:  row.AbandonedHibernateCount,
		LastAbandonedHibernateAt: row.LastAbandonedHibernateAt,
		LastActivityAt:           lastActivity,
		MetricNature:             row.MetricNature,
		ContextUsed:              row.ContextUsed,
		TokensRequestCount:       row.TokensRequestCount,
		ActivityCumulativeToks:   row.ActivityCumulativeToks,
	}, now)
	if !dec.Eligible {
		return false
	}

	opActor := domain.Actor{
		Kind:      domain.ActorOperator,
		UserID:    row.OwnerUserID,
		UserLogin: row.OwnerLogin,
	}
	_, hErr := s.warmHibernate.RequestHandoff(ctx, opActor, row.SessionID, handoffapp.RequestHandoffInput{
		Reason:           dec.Reason,
		TriggerKind:      domain.HandoffTriggerHibernate,
		TriggerContext:   dec.TriggerContext,
		TriggerThreshold: dec.TriggerThreshold,
		KeepContinuation: true,
	})
	if hErr != nil {
		s.logger.Warn("warm hibernate handoff request failed",
			slog.Int64("session_id", row.SessionID),
			slog.Int64("owner_user_id", row.OwnerUserID),
			slog.String("floor_kind", dec.FloorKind),
			slog.String("error", hErr.Error()),
		)
		return false
	}
	return true
}

// RunDeferredRetriesTick retries what a failed read or write left undone. It takes
// no tick lock: the list is this server's own, and a wake-up is claimed once.
func (s *Service) RunDeferredRetriesTick(ctx context.Context) (int, error) {
	if s.launches == nil {
		return 0, nil
	}
	return s.launches.RetryDeferred(ctx)
}
