package handoff

import (
	"context"
	"log/slog"
	"time"

	launchapp "odea/server/internal/app/launch"
	"odea/server/internal/domain"
	handoffports "odea/server/internal/ports/handoff"
)

func wakeWaitCauseForSeat(seatBounded bool) domain.WakeWaitCause {
	if seatBounded {
		return domain.WakeWaitSeatLevels
	}
	return domain.WakeWaitNoCredit
}

func (s *Service) recordWakeWaiting(
	ctx context.Context,
	sleeping domain.Handoff,
	predecessor domain.SessionDetail,
	cause domain.WakeWaitCause,
	wakeThreadID int64,
	now time.Time,
) {
	if s.stores.WakeWaits == nil || !cause.Valid() {
		return
	}
	var stageLines []domain.HandoffTransferredThread
	err := s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		changed, txErr := s.stores.WakeWaits.RecordHibernatedWakeWait(txCtx, sleeping.ID, cause, wakeThreadID, now)
		if txErr != nil || !changed {
			return txErr
		}
		if s.stores.WarmHibernate == nil {
			return nil
		}
		stageLines, txErr = s.postHandoffWakeWaitingLinesTx(txCtx, sleeping, predecessor, cause, now)
		return txErr
	})
	if err != nil {
		s.deferredLogger().Warn("record hibernated wake wait failed",
			slog.Int64("handoff_id", sleeping.ID),
			slog.String("cause", string(cause)),
			slog.String("error", err.Error()),
		)
		return
	}
	s.publishHandoffStageLines(ctx, sleeping.ID, stageLines, now)
}

func (s *Service) clearWakeWait(ctx context.Context, handoffID int64) {
	if s.stores.WakeWaits == nil || handoffID <= 0 {
		return
	}
	if err := s.stores.WakeWaits.ClearHibernatedWakeWait(ctx, handoffID); err != nil {
		s.deferredLogger().Warn("clear hibernated wake wait failed",
			slog.Int64("handoff_id", handoffID),
			slog.String("error", err.Error()),
		)
	}
}

func (s *Service) RetryWaitingHibernatedHandoffs(ctx context.Context) (int, error) {
	return s.retryWaitingHibernatedHandoffs(ctx, 0)
}

func (s *Service) RetryWaitingHibernatedHandoffsForOwner(ctx context.Context, ownerUserID int64) (int, error) {
	if ownerUserID <= 0 {
		return 0, nil
	}
	return s.retryWaitingHibernatedHandoffs(ctx, ownerUserID)
}

const DefaultWakeWaitRetryBatchLimit = 3

func (s *Service) retryWaitingHibernatedHandoffs(ctx context.Context, ownerUserID int64) (int, error) {
	if s == nil || s.stores.WakeWaits == nil {
		return 0, nil
	}
	waiting, err := s.stores.WakeWaits.ListWaitingHibernatedHandoffs(ctx, ownerUserID, DefaultWakeWaitRetryBatchLimit)
	if err != nil {
		return 0, err
	}
	woken := 0
	for _, item := range waiting {
		if woken >= DefaultWakeWaitRetryBatchLimit {
			break
		}
		if s.retryOneWaitingHibernatedHandoff(ctx, item) {
			woken++
		}
	}
	return woken, nil
}

func (s *Service) retryOneWaitingHibernatedHandoff(ctx context.Context, item handoffports.WaitingHibernatedHandoff) bool {
	if item.WakeThreadID <= 0 {
		s.clearWakeWait(ctx, item.HandoffID)
		return false
	}
	if s.stores.Sleeping != nil {
		participation, readErr := s.stores.Sleeping.ReadSleepingParticipation(ctx, item.WakeThreadID, item.HandoffID)
		if readErr != nil {
			if launchapp.RetriableWake(readErr) {
				s.deferredLogger().Warn("retry waiting hibernated handoff deferred on participation read",
					slog.Int64("handoff_id", item.HandoffID),
					slog.Int64("thread_id", item.WakeThreadID),
					slog.String("error", readErr.Error()),
				)
				return false
			}
			s.clearWakeWait(ctx, item.HandoffID)
			return false
		}
		if participation == domain.SleepingParticipationQuiet {
			s.clearWakeWait(ctx, item.HandoffID)
			return false
		}
	}
	ok, err := s.wakeHibernatedHandoff(ctx, item.HandoffID, item.WakeThreadID)
	if err == nil {
		return ok
	}
	if _, stillWaiting := domain.WakeWaitCauseOf(err); stillWaiting {
		return false
	}
	if launchapp.RetriableWake(err) {
		s.deferredLogger().Warn("retry waiting hibernated handoff deferred on read failure",
			slog.Int64("handoff_id", item.HandoffID),
			slog.Int64("thread_id", item.WakeThreadID),
			slog.String("error", err.Error()),
		)
		return false
	}
	s.deferredLogger().Warn("retry waiting hibernated handoff stopped on non-credit refusal",
		slog.Int64("handoff_id", item.HandoffID),
		slog.Int64("thread_id", item.WakeThreadID),
		slog.String("error", err.Error()),
	)
	s.clearWakeWait(ctx, item.HandoffID)
	return false
}
